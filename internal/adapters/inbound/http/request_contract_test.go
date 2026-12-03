package http

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sneypsleep90/mascake-api/internal/adapters/outbound/security"
	shopapp "github.com/Sneypsleep90/mascake-api/internal/application/shop"
	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/google/uuid"
	"time"
)

func TestDecodeJSONContract(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		body  string
		valid bool
	}{
		{name: "object", body: `{"name":"Anna"}`, valid: true},
		{name: "empty optional string", body: `{"name":""}`, valid: true},
		{name: "root null", body: `null`},
		{name: "null property", body: `{"name":null}`},
		{name: "unknown property", body: `{"other":1}`},
		{name: "two objects", body: `{} {}`},
		{name: "trailing garbage", body: `{} garbage`},
		{name: "array", body: `[]`},
		{name: "empty body", body: ``},
		{name: "oversized body", body: `{"name":"` + strings.Repeat("a", maxRequestBodyBytes) + `"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var target struct {
				Name string `json:"name"`
			}
			err := decodeJSON(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body)), &target)
			if (err == nil) != tt.valid {
				t.Fatalf("decodeJSON() error = %v, valid = %v", err, tt.valid)
			}
		})
	}
}

// Only persistence is replaced here; request parsing and application validation are real.
type writeContractRepository struct{ outbound.ShopRepository }

func (writeContractRepository) CreateCake(_ context.Context, _, _ uuid.UUID, cake shop.Cake) (shop.Cake, error) {
	return cake, nil
}

func (writeContractRepository) UpdateCake(_ context.Context, cake shop.Cake) (shop.Cake, error) {
	return cake, nil
}

func (writeContractRepository) UpdateSettings(_ context.Context, settings shop.Settings) (shop.Settings, error) {
	return settings, nil
}

func (writeContractRepository) Checkout(_ context.Context, _, _ uuid.UUID, input shop.Checkout) (shop.Order, error) {
	return shop.Order{ID: 1042}, nil
}

func (writeContractRepository) PatchCake(_ context.Context, id uuid.UUID, patch shop.CakePatch) (shop.Cake, error) {
	return shop.Cake{ID: id}, nil
}

func TestShopWriteContract(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tokens, err := security.NewJWTTokenService(strings.Repeat("c", 32), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := tokens.Generate(uuid.New(), domain.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	customer, err := tokens.Generate(uuid.New(), domain.RoleCustomer)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(logger, nil, nil, nil, tokens, shopapp.NewService(writeContractRepository{}), t.TempDir())
	cakeID := "11111111-1111-4111-8111-111111111111"
	cake := `{"nameEn":"Honey","nameRu":"Медовик","category":"BIRTHDAY","pricePerKg":3300}`
	settings := `{"promoEnabled":false,"discountPercent":0,"deliveryFee":0,"freeDeliveryFrom":0,"openTime":"09:00","closeTime":"21:00","contactPhone":"+7 999 123-45-67"}`
	checkout := `{"customerName":"Anna","phone":"+7 999 123-45-67","isDelivery":false,"dateTime":"tomorrow","items":[{"cakeId":"` + cakeID + `","weightKg":1.5,"quantity":1}]}`
	for _, tt := range []struct {
		name, method, path, body string
		customer                 bool
		status                   int
	}{
		{name: "valid cake defaults", method: "POST", path: "/admin/cakes", body: cake, status: 201},
		{name: "client cake ID", method: "POST", path: "/admin/cakes", body: strings.Replace(cake, `"nameEn"`, `"id":"`+cakeID+`","nameEn"`, 1), status: 400},
		{name: "client cake ID on PUT", method: "PUT", path: "/admin/cakes/" + cakeID, body: strings.Replace(cake, `"nameEn"`, `"id":"`+cakeID+`","nameEn"`, 1), status: 400},
		{name: "null optional cake field", method: "POST", path: "/admin/cakes", body: strings.Replace(cake, `"nameEn"`, `"stock":null,"nameEn"`, 1), status: 400},
		{name: "null array element", method: "POST", path: "/admin/cakes", body: strings.Replace(cake, `"nameEn"`, `"tags":[null],"nameEn"`, 1), status: 400},
		{name: "valid settings including zero", method: "PUT", path: "/admin/settings", body: settings, status: 200},
		{name: "missing required boolean", method: "PUT", path: "/admin/settings", body: strings.Replace(settings, `"promoEnabled":false,`, ``, 1), status: 400},
		{name: "missing required fee", method: "PUT", path: "/admin/settings", body: strings.Replace(settings, `"deliveryFee":0,`, ``, 1), status: 400},
		{name: "valid pickup", method: "POST", path: "/orders", body: checkout, customer: true, status: 201},
		{name: "missing delivery mode", method: "POST", path: "/orders", body: strings.Replace(checkout, `"isDelivery":false,`, ``, 1), customer: true, status: 400},
		{name: "null nested field", method: "POST", path: "/orders", body: strings.Replace(checkout, `"weightKg":1.5`, `"weightKg":null`, 1), customer: true, status: 400},
		{name: "unknown checkout total", method: "POST", path: "/orders", body: strings.Replace(checkout, `"customerName"`, `"total":1,"customerName"`, 1), customer: true, status: 400},
		{name: "valid false and zero patch", method: "PATCH", path: "/admin/cakes/" + cakeID, body: `{"available":false,"stock":0}`, status: 200},
		{name: "mixed null patch", method: "PATCH", path: "/admin/cakes/" + cakeID, body: `{"available":false,"stock":null}`, status: 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/api/v1/shop"+tt.path, strings.NewReader(tt.body))
			token := admin
			if tt.customer {
				token = customer
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Idempotency-Key", uuid.NewString())
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			if recorder.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, tt.status, recorder.Body.String())
			}
		})
	}
}

func TestImageUploadRejectsCorruptPayload(t *testing.T) {
	t.Parallel()
	var valid bytes.Buffer
	if err := png.Encode(&valid, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		data   []byte
		status int
	}{
		{name: "valid PNG", data: valid.Bytes(), status: 201},
		{name: "truncated PNG after header", data: valid.Bytes()[:33], status: 400},
		{name: "invalid format", data: []byte("not an image"), status: 400},
		{name: "oversized file", data: bytes.Repeat([]byte("x"), maxImageBytes+1), status: 413},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "cake.png")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = part.Write(tt.data); err != nil {
				t.Fatal(err)
			}
			if err = writer.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", "/images", &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			recorder := httptest.NewRecorder()
			(&ImageHandler{directory: t.TempDir()}).Upload(recorder, req)
			if recorder.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, tt.status, recorder.Body.String())
			}
			if tt.status == 201 {
				var response map[string]string
				if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(response["imageUrl"], "/uploads/") {
					t.Fatalf("invalid image URL: %v", response)
				}
			}
		})
	}
}
