//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	httpadapter "github.com/Sneypsleep90/mascake-api/internal/adapters/inbound/http"
	"github.com/Sneypsleep90/mascake-api/internal/adapters/outbound/postgres"
	"github.com/Sneypsleep90/mascake-api/internal/adapters/outbound/security"
	"github.com/Sneypsleep90/mascake-api/internal/application/auth"
	"github.com/Sneypsleep90/mascake-api/internal/application/cakes"
	"github.com/Sneypsleep90/mascake-api/internal/application/orders"
	shopapp "github.com/Sneypsleep90/mascake-api/internal/application/shop"
	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/Sneypsleep90/mascake-api/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type contractFixture struct {
	router    http.Handler
	pool      *pgxpool.Pool
	admin     string
	adminUser domain.User
	shop      *postgres.ShopRepository
	visited   map[string]bool
	mu        sync.Mutex
}

// TEST_DATABASE_URL points to a test PostgreSQL server with CREATEDB permission.
// No tables in the supplied database are touched; every fixture owns a new database.
func newContractFixture(t *testing.T) *contractFixture {
	t.Helper()
	return newContractFixtureAtVersion(t, 0)
}

func newContractFixtureAtVersion(t *testing.T, version int64) *contractFixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run isolated PostgreSQL integration tests")
	}
	adminConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	connection, err := pgx.ConnectConfig(t.Context(), adminConfig)
	if err != nil {
		t.Fatal(err)
	}
	databaseName := "mascake_contract_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	identifier := pgx.Identifier{databaseName}.Sanitize()
	if _, err = connection.Exec(t.Context(), "CREATE DATABASE "+identifier); err != nil {
		connection.Close(context.Background())
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := connection.Exec(ctx, "DROP DATABASE "+identifier+" WITH (FORCE)"); err != nil {
			t.Errorf("dropping test database: %v", err)
		}
		connection.Close(ctx)
	})
	dbConfig := adminConfig.Copy()
	dbConfig.Database = databaseName
	db := stdlib.OpenDB(*dbConfig)
	t.Cleanup(func() { _ = db.Close() })
	var connectedDatabase string
	if err := db.QueryRowContext(t.Context(), "SELECT current_database()").Scan(&connectedDatabase); err != nil {
		t.Fatal(err)
	}
	if connectedDatabase != databaseName {
		t.Fatal("refusing to migrate a database not created by this fixture")
	}
	goose.SetBaseFS(migrations.Files)
	if err = goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if version == 0 {
		err = goose.UpContext(t.Context(), db, ".")
	} else {
		err = goose.UpToContext(t.Context(), db, ".", version)
	}
	closeErr := db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	poolConfig.ConnConfig = dbConfig
	pool, err := pgxpool.NewWithConfig(t.Context(), poolConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tokens, err := security.NewJWTTokenService(strings.Repeat("integration-secret-", 3), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	users := postgres.NewUserRepository(pool)
	hasher := security.NewBcryptPasswordHasher()
	passwordHash, err := hasher.Hash("AdminPassword123")
	if err != nil {
		t.Fatal(err)
	}
	adminUser, err := users.Create(t.Context(), domain.User{
		ID: uuid.New(), Name: "Administrator", Email: "admin@example.com", Phone: "",
		PasswordHash: passwordHash, Role: domain.RoleAdmin, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	adminToken, err := tokens.Generate(adminUser.ID, adminUser.Role)
	if err != nil {
		t.Fatal(err)
	}
	cakeRepository := postgres.NewCakeRepository(pool)
	shopRepository := postgres.NewShopRepository(pool)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &contractFixture{
		router: httpadapter.NewRouter(
			logger, auth.NewService(users, hasher, tokens), cakes.NewService(cakeRepository, users),
			orders.NewService(postgres.NewOrderRepository(pool), cakeRepository, users), tokens,
			shopapp.NewService(shopRepository), t.TempDir(),
		),
		pool: pool, admin: adminToken, adminUser: adminUser, shop: shopRepository, visited: make(map[string]bool),
	}
}

func (f *contractFixture) request(method, path, token string, body any, key string) *httptest.ResponseRecorder {
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			panic(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	return f.serve(req)
}

func (f *contractFixture) serve(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	if rec.Code >= 200 && rec.Code < 300 {
		f.mu.Lock()
		f.visited[req.Method+" "+req.URL.Path] = true
		f.mu.Unlock()
	}
	return rec
}

func expectStatus(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status = %d, want %d: %s", response.Code, status, response.Body.String())
	}
	if status == http.StatusNoContent && response.Body.Len() != 0 {
		t.Fatal("204 response must have no body")
	}
}

func decodeResponse[T any](t *testing.T, response *httptest.ResponseRecorder, status int) T {
	t.Helper()
	expectStatus(t, response, status)
	if !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatal("response must be JSON")
	}
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func expectError(t *testing.T, response *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	result := decodeResponse[map[string]any](t, response, status)
	if result["message"] == "" || result["message"] == nil || result["code"] == "" || result["code"] == nil {
		t.Fatalf("invalid error response: %v", result)
	}
	if message != "" && result["message"] != message {
		t.Fatalf("message = %q, want %q", result["message"], message)
	}
}

func (f *contractFixture) register(t *testing.T, email string) inbound.AuthResult {
	t.Helper()
	response := f.request("POST", "/api/v1/auth/register", "", map[string]any{
		"name": "Анна Соколова", "phone": "+7 999 123-45-67", "email": email, "password": "ExamplePass123", "role": "CUSTOMER",
	}, "")
	result := decodeResponse[inbound.AuthResult](t, response, 201)
	if result.AccessToken == "" || result.User.ID == uuid.Nil || result.User.Role != domain.RoleCustomer {
		t.Fatalf("invalid auth response: %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), "password") {
		t.Fatal("password data exposed")
	}
	return result
}

func cakeInput() map[string]any {
	return map[string]any{
		"nameEn": "Honey Cake", "nameRu": "Медовик", "category": "BIRTHDAY", "pricePerKg": 3300,
		"imageKey": "cake_1birth", "imageUrl": "", "descEn": "Honey sponge and cream", "descRu": "Медовые коржи и крем",
		"tags": []string{"BESTSELLER"}, "isPerPiece": false, "available": true, "stock": 10, "onPromo": true,
	}
}

func (f *contractFixture) createCake(t *testing.T, body map[string]any) shop.Cake {
	t.Helper()
	return decodeResponse[shop.Cake](t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, uuid.NewString()), 201)
}

func checkoutInput(cakeID uuid.UUID, delivery bool) shop.Checkout {
	return shop.Checkout{
		CustomerName: "Анна Соколова", Phone: "+7 999 123-45-67", IsDelivery: delivery,
		Address: "Москва, ул. Тверская, 12", DateTime: qaFutureDate(), SpecialRequest: "С днём рождения",
		Items: []shop.CartItem{{CakeID: cakeID, WeightKg: 1.5, Quantity: 1}},
	}
}

func (f *contractFixture) quotedCheckout(t *testing.T, token string, input shop.Checkout) shop.Checkout {
	t.Helper()
	input.QuoteID = nil
	quote := decodeResponse[shop.Quote](t, f.request("POST", "/api/v1/shop/orders/quote", token, input, ""), 200)
	input.QuoteID = &quote.QuoteID
	return input
}

func orderPath(id int64) string         { return "/api/v1/shop/orders/" + strconv.FormatInt(id, 10) }
func adminOrderPath(id int64) string    { return "/api/v1/shop/admin/orders/" + strconv.FormatInt(id, 10) }
func adminCakePath(id uuid.UUID) string { return "/api/v1/shop/admin/cakes/" + id.String() }

func TestAPIContractAllOperations(t *testing.T) {
	f := newContractFixture(t)
	decodeResponse[map[string]string](t, f.request("GET", "/health", "", nil, ""), 200)
	if got := decodeResponse[[]shop.Cake](t, f.request("GET", "/api/v1/shop/cakes", "", nil, ""), 200); got == nil || len(got) != 0 {
		t.Fatalf("empty catalog = %v", got)
	}
	customer := f.register(t, " ANNA@EXAMPLE.COM ")
	other := f.register(t, "other@example.com")
	if customer.User.Email != "anna@example.com" {
		t.Fatalf("email not normalized: %q", customer.User.Email)
	}
	login := decodeResponse[inbound.AuthResult](t, f.request("POST", "/api/v1/auth/login", "", map[string]string{"email": "ANNA@example.com", "password": "ExamplePass123"}, ""), 200)
	if login.User.ID != customer.User.ID {
		t.Fatal("login identity mismatch")
	}
	adminLogin := decodeResponse[inbound.AuthResult](t, f.request("POST", "/api/v1/auth/login", "", map[string]string{"email": "admin@example.com", "password": "AdminPassword123"}, ""), 200)
	if adminLogin.User.Role != domain.RoleAdmin {
		t.Fatal("admin login role mismatch")
	}
	profile := decodeResponse[domain.User](t, f.request("GET", "/api/v1/me", customer.AccessToken, nil, ""), 200)
	if profile.ID != customer.User.ID || profile.CreatedAt.IsZero() {
		t.Fatal("invalid profile")
	}
	profile = decodeResponse[domain.User](t, f.request("PATCH", "/api/v1/me", customer.AccessToken, map[string]string{"name": "Новое имя", "phone": "+7 999 555-44-33", "email": "new@example.com"}, ""), 200)
	if profile.Name != "Новое имя" || profile.Email != "new@example.com" || profile.Role != domain.RoleCustomer {
		t.Fatalf("profile patch = %+v", profile)
	}
	expectError(t, f.request("PATCH", "/api/v1/me", customer.AccessToken, map[string]string{"email": "other@example.com"}, ""), 409, "email already registered")
	expectError(t, f.request("PATCH", "/api/v1/me", customer.AccessToken, map[string]string{"role": "ADMIN"}, ""), 400, "")
	expectError(t, f.request("POST", "/api/v1/auth/register", "", map[string]string{"name": "x", "email": "new@example.com", "password": "ExamplePass123"}, ""), 409, "email already registered")
	expectError(t, f.request("POST", "/api/v1/auth/register", "", map[string]string{"name": "x", "email": "hacker@example.com", "password": "ExamplePass123", "role": "ADMIN"}, ""), 400, "")
	expectError(t, f.request("POST", "/api/v1/auth/login", "", map[string]string{"email": "new@example.com", "password": "wrong password"}, ""), 401, "")
	settings := decodeResponse[shop.Settings](t, f.request("GET", "/api/v1/shop/settings", "", nil, ""), 200)
	settings.PromoEnabled = true
	settings.DiscountPercent = 15
	settings.DeliveryFee = 300
	settings.FreeDeliveryFrom = 7000
	decodeResponse[shop.Settings](t, f.request("PUT", "/api/v1/shop/admin/settings", f.admin, settings, ""), 200)
	if got := decodeResponse[shop.Settings](t, f.request("GET", "/api/v1/shop/admin/settings", f.admin, nil, ""), 200); got != settings {
		t.Fatal("settings were not persisted")
	}
	cake := f.createCake(t, cakeInput())
	cakePath := adminCakePath(cake.ID)
	decodeResponse[shop.Cake](t, f.request("GET", cakePath, f.admin, nil, ""), 200)
	decodeResponse[shop.Cake](t, f.request("GET", "/api/v1/shop/cakes/"+cake.ID.String(), "", nil, ""), 200)
	decodeResponse[[]shop.Cake](t, f.request("GET", "/api/v1/shop/admin/cakes", f.admin, nil, ""), 200)
	catalog := decodeResponse[[]shop.Cake](t, f.request("GET", "/api/v1/shop/cakes?q=мЕдОв&category=BIRTHDAY&tag=BESTSELLER&onPromo=true&sort=price_asc&limit=1&offset=0", "", nil, ""), 200)
	if len(catalog) != 1 || catalog[0].ID != cake.ID {
		t.Fatalf("catalog filter failed: %+v", catalog)
	}
	if got := decodeResponse[[]shop.Cake](t, f.request("GET", "/api/v1/shop/cakes?offset=1", "", nil, ""), 200); got == nil || len(got) != 0 {
		t.Fatal("pagination must return []")
	}
	patch := decodeResponse[shop.Cake](t, f.request("PATCH", cakePath, f.admin, map[string]any{"available": false, "stock": 0}, ""), 200)
	if patch.Available || patch.Stock != 0 || patch.PricePerKg != 3300 || !patch.OnPromo {
		t.Fatalf("patch changed other fields: %+v", patch)
	}
	input := checkoutInput(cake.ID, true)
	expectError(t, f.request("POST", "/api/v1/shop/orders/quote", customer.AccessToken, input, ""), 409, "cake is unavailable or insufficient stock")
	decodeResponse[shop.Cake](t, f.request("PATCH", cakePath, f.admin, map[string]any{"available": true, "stock": 10}, ""), 200)
	input = f.quotedCheckout(t, customer.AccessToken, input)
	key := uuid.NewString()
	order := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, input, key), 201)
	if order.ID <= 0 || order.Status != shop.New || order.CreatedAt < 1_000_000_000_000 {
		t.Fatalf("invalid order identity/date/status: %+v", order)
	}
	if order.Subtotal != 4950 || order.Discount != 743 || order.DeliveryFee != 300 || order.Total != 4507 {
		t.Fatalf("contract calculation = %+v", order)
	}
	if len(order.Items) != 1 || order.Items[0].Name != "Honey Cake" || order.Items[0].UnitPrice != 4950 {
		t.Fatalf("invalid item snapshot: %+v", order.Items)
	}
	retry := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, input, key), 201)
	if !reflect.DeepEqual(retry, order) {
		t.Fatal("retry returned a different order")
	}
	changed := input
	changed.SpecialRequest = "different request"
	expectError(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, changed, key), 409, "idempotency key already used for another checkout")
	remaining := decodeResponse[shop.Cake](t, f.request("GET", cakePath, f.admin, nil, ""), 200)
	if remaining.Stock != 9 {
		t.Fatalf("stock after retry = %d", remaining.Stock)
	}
	expectError(t, f.request("GET", orderPath(order.ID), other.AccessToken, nil, ""), 404, "")
	decodeResponse[shop.Order](t, f.request("GET", orderPath(order.ID), customer.AccessToken, nil, ""), 200)
	decodeResponse[shop.Order](t, f.request("GET", adminOrderPath(order.ID), f.admin, nil, ""), 200)
	my := decodeResponse[[]shop.Order](t, f.request("GET", "/api/v1/shop/orders/my?status=NEW&limit=1", customer.AccessToken, nil, ""), 200)
	if len(my) != 1 || my[0].ID != order.ID {
		t.Fatalf("my orders = %+v", my)
	}
	if got := decodeResponse[[]shop.Order](t, f.request("GET", "/api/v1/shop/orders/my", other.AccessToken, nil, ""), 200); got == nil || len(got) != 0 {
		t.Fatal("another customer's orders leaked")
	}
	all := decodeResponse[[]shop.Order](t, f.request("GET", "/api/v1/shop/admin/orders?from=1&to=253402300799999", f.admin, nil, ""), 200)
	if len(all) != 1 {
		t.Fatalf("admin orders = %+v", all)
	}
	if got := decodeResponse[[]shop.Order](t, f.request("GET", "/api/v1/shop/orders/my?to=1", customer.AccessToken, nil, ""), 200); got == nil || len(got) != 0 {
		t.Fatal("exclusive upper date bound failed")
	}
	expectError(t, f.request("PATCH", adminOrderPath(order.ID)+"/status", f.admin, map[string]string{"status": "COMPLETED"}, ""), 409, "request conflicts with the current resource state")
	for _, status := range []shop.Status{shop.Preparing, shop.OutForDelivery, shop.Completed, shop.Completed} {
		updated := decodeResponse[shop.Order](t, f.request("PATCH", adminOrderPath(order.ID)+"/status", f.admin, map[string]shop.Status{"status": status}, ""), 200)
		if updated.Status != status {
			t.Fatal("order status was not updated")
		}
	}
	expectError(t, f.request("PATCH", adminOrderPath(order.ID)+"/status", f.admin, map[string]string{"status": "CANCELLED"}, ""), 409, "request conflicts with the current resource state")
	expectError(t, f.request("PATCH", adminOrderPath(order.ID)+"/status", f.admin, map[string]string{"status": "READY"}, ""), 400, "")
	// Changes to a cake cannot rewrite the already saved order item snapshot.
	replacement := cakeInput()
	replacement["nameEn"] = "New name"
	replacement["pricePerKg"] = 9000
	replacement["stock"] = 9
	decodeResponse[shop.Cake](t, f.request("PUT", cakePath, f.admin, replacement, ""), 200)
	history := decodeResponse[shop.Order](t, f.request("GET", orderPath(order.ID), customer.AccessToken, nil, ""), 200)
	if !reflect.DeepEqual(history.Items, order.Items) || history.Total != 4507 {
		t.Fatal("history changed with cake edit")
	}
	customers := decodeResponse[[]shop.Customer](t, f.request("GET", "/api/v1/shop/admin/customers", f.admin, nil, ""), 200)
	if len(customers) != 2 {
		t.Fatalf("customers must include accounts with zero orders: %+v", customers)
	}
	if customers[0].ID != customer.User.ID || customers[0].OrdersCount != 1 || customers[0].TotalSpent != 4507 {
		t.Fatalf("customer totals = %+v", customers)
	}
	analytics := decodeResponse[shop.Analytics](t, f.request("GET", "/api/v1/shop/admin/analytics", f.admin, nil, ""), 200)
	if analytics.TodayRevenue != 4507 || analytics.WeekRevenue != 4507 || analytics.OrdersByStatus[shop.Completed] != 1 || analytics.CustomersCount != 2 {
		t.Fatalf("analytics = %+v", analytics)
	}
	if len(analytics.RevenueLast7Days) != 7 || len(analytics.OrdersByStatus) != 5 || len(analytics.BestSellers) != 1 || analytics.BestSellers[0].NameEn != "Honey Cake" {
		t.Fatalf("invalid analytics shape/snapshot: %+v", analytics)
	}
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var multipartData bytes.Buffer
	writer := multipart.NewWriter(&multipartData)
	part, err := writer.CreateFormFile("file", "cake.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(imageData.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	upload := httptest.NewRequest("POST", "/api/v1/shop/admin/images", &multipartData)
	upload.Header.Set("Content-Type", writer.FormDataContentType())
	upload.Header.Set("Authorization", "Bearer "+f.admin)
	imageResult := decodeResponse[map[string]string](t, f.serve(upload), 201)
	imageResponse := f.request("GET", imageResult["imageUrl"], "", nil, "")
	expectStatus(t, imageResponse, 200)
	if !bytes.Equal(imageResponse.Body.Bytes(), imageData.Bytes()) || imageResponse.Header().Get("Content-Type") != "image/png" {
		t.Fatal("public image bytes/content type differ")
	}
	expectStatus(t, f.request("DELETE", cakePath, f.admin, nil, ""), 204)
	decodeResponse[shop.Order](t, f.request("GET", orderPath(order.ID), customer.AccessToken, nil, ""), 200)
	expectError(t, f.request("GET", "/api/v1/shop/cakes/"+cake.ID.String(), "", nil, ""), 404, "")
	f.assertAllOperationsCovered(t)
}

func (f *contractFixture) assertAllOperationsCovered(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "api", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err = json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	count := 0
	for path, operations := range spec.Paths {
		for method := range operations {
			if !strings.Contains(" get post put patch delete ", " "+method+" ") {
				continue
			}
			count++
			matched := false
			for visited := range f.visited {
				verb, url, _ := strings.Cut(visited, " ")
				if verb != strings.ToUpper(method) {
					continue
				}
				parts, pattern := strings.Split(url, "/"), strings.Split(path, "/")
				if len(parts) != len(pattern) {
					continue
				}
				match := true
				for i, part := range pattern {
					if !strings.HasPrefix(part, "{") && part != parts[i] {
						match = false
						break
					}
				}
				if match {
					matched = true
					break
				}
			}
			if !matched {
				t.Errorf("no successful HTTP check for %s %s", strings.ToUpper(method), path)
			}
		}
	}
	t.Logf("exercised %d OpenAPI operations", count)
}

func TestAPIContractAccessAndValidation(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	seller := decodeResponse[inbound.AuthResult](t, f.request("POST", "/api/v1/auth/register", "", map[string]string{
		"name": "Seller", "email": "seller@example.com", "password": "ExamplePass123", "role": "SELLER",
	}, ""), 201)
	for _, path := range []string{"/api/v1/me", "/api/v1/shop/orders/my", "/api/v1/shop/admin/cakes", "/api/v1/shop/admin/analytics"} {
		expectError(t, f.request("GET", path, "", nil, ""), 401, "")
		expectError(t, f.request("GET", path, "invalid", nil, ""), 401, "")
	}
	for _, token := range []string{customer.AccessToken, seller.AccessToken} {
		expectError(t, f.request("GET", "/api/v1/shop/admin/orders", token, nil, ""), 403, "")
	}
	for _, token := range []string{f.admin, seller.AccessToken} {
		expectError(t, f.request("GET", "/api/v1/shop/orders/my", token, nil, ""), 403, "")
	}
	for _, path := range []string{
		"/api/v1/shop/cakes?limit=0", "/api/v1/shop/cakes?limit=501", "/api/v1/shop/cakes?offset=-1",
		"/api/v1/shop/cakes?offset=10000001", "/api/v1/shop/cakes?category=UNKNOWN",
		"/api/v1/shop/cakes?tag=UNKNOWN", "/api/v1/shop/cakes?sort=UNKNOWN", "/api/v1/shop/cakes?onPromo=maybe",
		"/api/v1/shop/cakes/not-a-uuid", "/api/v1/shop/cakes/00000000-0000-0000-0000-000000000000",
		"/api/v1/shop/cakes?q=" + strings.Repeat("x", 501),
	} {
		expectError(t, f.request("GET", path, "", nil, ""), 400, "")
	}
	for _, path := range []string{
		"/api/v1/shop/orders/0", "/api/v1/shop/orders/not-a-number", "/api/v1/shop/orders/my?status=UNKNOWN",
		"/api/v1/shop/orders/my?from=-1", "/api/v1/shop/orders/my?to=253402300800000",
		"/api/v1/shop/orders/my?from=100&to=99",
	} {
		expectError(t, f.request("GET", path, customer.AccessToken, nil, ""), 400, "")
	}
	for _, key := range []string{"", "not-a-uuid", uuid.Nil.String()} {
		expectError(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, checkoutInput(uuid.New(), false), key), 400, "")
	}
	expectError(t, f.request("POST", "/api/v1/shop/orders/quote", customer.AccessToken, checkoutInput(uuid.New(), false), ""), 404, "")
	expectError(t, f.request("GET", "/uploads/invalid.png", "", nil, ""), 404, "")
	expectError(t, f.request("GET", "/uploads/"+uuid.NewString()+".png", "", nil, ""), 404, "")
}

func TestAPIContractConcurrentCheckoutAndCancellation(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	other := f.register(t, "other@example.com")
	body := cakeInput()
	body["stock"] = 3
	cake := f.createCake(t, body)
	input := f.quotedCheckout(t, customer.AccessToken, checkoutInput(cake.ID, false))
	key := uuid.NewString()
	const attempts = 8
	responses := make([]*httptest.ResponseRecorder, attempts)
	var group sync.WaitGroup
	start := make(chan struct{})
	for i := range attempts {
		group.Go(func() {
			<-start
			responses[i] = f.request("POST", "/api/v1/shop/orders", customer.AccessToken, input, key)
		})
	}
	close(start)
	group.Wait()
	var order shop.Order
	for i, response := range responses {
		got := decodeResponse[shop.Order](t, response, 201)
		if i == 0 {
			order = got
		}
		if got.ID != order.ID {
			t.Fatal("concurrent retries created duplicate orders")
		}
	}
	remaining := decodeResponse[shop.Cake](t, f.request("GET", adminCakePath(cake.ID), f.admin, nil, ""), 200)
	if remaining.Stock != 2 {
		t.Fatalf("concurrent retries deducted stock more than once: %d", remaining.Stock)
	}
	// The same key belongs to a different customer's independent logical attempt.
	otherInput := f.quotedCheckout(t, other.AccessToken, input)
	otherOrder := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", other.AccessToken, otherInput, key), 201)
	if otherOrder.ID == order.ID {
		t.Fatal("idempotency keys must be scoped by customer")
	}
	start = make(chan struct{})
	for i := range attempts {
		group.Go(func() {
			<-start
			responses[i] = f.request("POST", "/api/v1/shop/orders", customer.AccessToken, input, uuid.NewString())
		})
	}
	close(start)
	group.Wait()
	success := 0
	for _, response := range responses {
		if response.Code == 201 {
			success++
		} else {
			expectError(t, response, 409, "cake is unavailable or insufficient stock")
		}
	}
	if success != 1 {
		t.Fatalf("last stock accepted %d distinct orders, want 1", success)
	}
	remaining = decodeResponse[shop.Cake](t, f.request("GET", adminCakePath(cake.ID), f.admin, nil, ""), 200)
	if remaining.Stock != 0 {
		t.Fatalf("stock after competing checkouts = %d", remaining.Stock)
	}
	decodeResponse[shop.Cake](t, f.request("PATCH", adminCakePath(cake.ID), f.admin, map[string]bool{"available": false}, ""), 200)
	start = make(chan struct{})
	for i := range attempts {
		group.Go(func() {
			<-start
			responses[i] = f.request("PATCH", adminOrderPath(order.ID)+"/status", f.admin, map[string]string{"status": "CANCELLED"}, "")
		})
	}
	close(start)
	group.Wait()
	for _, response := range responses {
		decodeResponse[shop.Order](t, response, 200)
	}
	remaining = decodeResponse[shop.Cake](t, f.request("GET", adminCakePath(cake.ID), f.admin, nil, ""), 200)
	if remaining.Stock != 1 || remaining.Available {
		t.Fatalf("cancellation must restore once and preserve disabled flag: %+v", remaining)
	}
	retry := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, input, key), 201)
	if retry.ID != order.ID || retry.Status != shop.Cancelled {
		t.Fatal("retry must return current status without rechecking stock")
	}
	expectStatus(t, f.request("DELETE", adminCakePath(cake.ID), f.admin, nil, ""), 204)
	decodeResponse[shop.Order](t, f.request("PATCH", adminOrderPath(otherOrder.ID)+"/status", f.admin, map[string]string{"status": "CANCELLED"}, ""), 200)
	expectError(t, f.request("GET", "/api/v1/shop/cakes/"+cake.ID.String(), "", nil, ""), 404, "")
	var stock int
	var deleted, available bool
	if err := f.pool.QueryRow(t.Context(), "SELECT stock, deleted, available FROM shop_cakes WHERE id = $1", cake.ID).Scan(&stock, &deleted, &available); err != nil {
		t.Fatal(err)
	}
	if stock != 2 || !deleted || available {
		t.Fatalf("cancel resurrected deleted cake: stock=%d deleted=%v available=%v", stock, deleted, available)
	}
	customers := decodeResponse[[]shop.Customer](t, f.request("GET", "/api/v1/shop/admin/customers", f.admin, nil, ""), 200)
	for _, summary := range customers {
		if summary.ID == other.User.ID && (summary.OrdersCount != 1 || summary.TotalSpent != 0) {
			t.Fatalf("cancelled order totals = %+v", summary)
		}
	}
	analytics := decodeResponse[shop.Analytics](t, f.request("GET", "/api/v1/shop/admin/analytics", f.admin, nil, ""), 200)
	if analytics.OrdersByStatus[shop.Cancelled] != 2 || analytics.OrdersByStatus[shop.New] != 1 || analytics.TodayRevenue != 4207 {
		t.Fatalf("analytics after cancellations = %+v", analytics)
	}
}

func TestAPIContractPickupAndDemand(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	body := cakeInput()
	body["stock"] = 2
	cake := f.createCake(t, body)
	input := checkoutInput(cake.ID, false)
	input.Items = append(input.Items, shop.CartItem{CakeID: cake.ID, WeightKg: 2, Quantity: 2})
	expectError(t, f.request("POST", "/api/v1/shop/orders/quote", customer.AccessToken, input, ""), 409, "cake is unavailable or insufficient stock")
	if cakeAfter := decodeResponse[shop.Cake](t, f.request("GET", adminCakePath(cake.ID), f.admin, nil, ""), 200); cakeAfter.Stock != 2 {
		t.Fatal("failed checkout reduced stock")
	}
	input.Items[1].Quantity = 1
	input = f.quotedCheckout(t, customer.AccessToken, input)
	order := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, input, uuid.NewString()), 201)
	if len(order.Items) != 2 || order.DeliveryFee != 0 || order.Address != "" {
		t.Fatalf("pickup/duplicate cake positions = %+v", order)
	}
	decodeResponse[shop.Order](t, f.request("PATCH", adminOrderPath(order.ID)+"/status", f.admin, map[string]string{"status": "PREPARING"}, ""), 200)
	expectError(t, f.request("PATCH", adminOrderPath(order.ID)+"/status", f.admin, map[string]string{"status": "OUT_FOR_DELIVERY"}, ""), 409, "request conflicts with the current resource state")
	decodeResponse[shop.Order](t, f.request("PATCH", adminOrderPath(order.ID)+"/status", f.admin, map[string]string{"status": "COMPLETED"}, ""), 200)
	// Delivery cannot bypass its OUT_FOR_DELIVERY stage.
	decodeResponse[shop.Cake](t, f.request("PATCH", adminCakePath(cake.ID), f.admin, map[string]int{"stock": 2}, ""), 200)
	deliveryInput := f.quotedCheckout(t, customer.AccessToken, checkoutInput(cake.ID, true))
	delivery := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, deliveryInput, uuid.NewString()), 201)
	decodeResponse[shop.Order](t, f.request("PATCH", adminOrderPath(delivery.ID)+"/status", f.admin, map[string]string{"status": "PREPARING"}, ""), 200)
	expectError(t, f.request("PATCH", adminOrderPath(delivery.ID)+"/status", f.admin, map[string]string{"status": "COMPLETED"}, ""), 409, "request conflicts with the current resource state")
}

func TestAPIContractAnalyticsMoscowDays(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	cake := f.createCake(t, cakeInput())
	// At 21:00 UTC a new day starts in Moscow. Include all active statuses,
	// exclude cancelled revenue, and include both ends of the seven-day window correctly.
	for i, tt := range []struct {
		created string
		status  shop.Status
	}{
		{created: "2026-11-30T20:59:59Z", status: shop.Completed},
		{created: "2026-11-30T21:00:00Z", status: shop.New},
		{created: "2026-11-24T21:00:00Z", status: shop.Preparing},
		{created: "2026-11-24T20:59:59Z", status: shop.Completed},
		{created: "2026-11-30T22:00:00Z", status: shop.Cancelled},
	} {
		input := f.quotedCheckout(t, customer.AccessToken, checkoutInput(cake.ID, true))
		order := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, input, uuid.NewString()), 201)
		created, err := time.Parse(time.RFC3339, tt.created)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.pool.Exec(t.Context(), "UPDATE shop_orders SET created_at=$2,status=$3 WHERE id=$1", order.ID, created, tt.status); err != nil {
			t.Fatalf("fixture %d: %v", i, err)
		}
	}
	now, err := time.Parse(time.RFC3339, "2026-12-01T10:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	analytics, err := f.shop.Analytics(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	if analytics.TodayRevenue != 4507 || analytics.WeekRevenue != 13521 || len(analytics.RevenueLast7Days) != 7 {
		t.Fatalf("Moscow revenue = %+v", analytics)
	}
	for i, day := range analytics.RevenueLast7Days {
		want := fmt.Sprintf("2026-11-%02d", 25+i)
		if i == 6 {
			want = "2026-12-01"
		}
		if day.Date != want {
			t.Fatalf("day %d = %s, want %s", i, day.Date, want)
		}
	}
	if len(analytics.BestSellers) != 1 || analytics.BestSellers[0].Quantity != 4 {
		t.Fatalf("best sellers must exclude cancelled orders: %+v", analytics.BestSellers)
	}
}
