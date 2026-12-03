//go:build integration

package http_test

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/google/uuid"
)

type qaItem struct {
	CakeID    uuid.UUID `json:"cakeId"`
	Name      string    `json:"name"`
	NameRu    string    `json:"nameRu"`
	SaleUnit  *string   `json:"saleUnit"`
	WeightKg  float64   `json:"weightKg"`
	Quantity  int       `json:"quantity"`
	UnitPrice int64     `json:"unitPrice"`
}

type qaQuote struct {
	QuoteID     uuid.UUID `json:"quoteId"`
	ExpiresAt   time.Time `json:"expiresAt"`
	Items       []qaItem  `json:"items"`
	Subtotal    int64     `json:"subtotal"`
	DeliveryFee int64     `json:"deliveryFee"`
	Discount    int64     `json:"discount"`
	Total       int64     `json:"total"`
}

func qaFutureDate() string {
	moscow := time.FixedZone("Europe/Moscow", 3*60*60)
	now := time.Now().In(moscow).AddDate(0, 0, 2)
	return time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, moscow).Format(time.RFC3339)
}

func qaInput(cakeID uuid.UUID, delivery bool) shop.Checkout {
	input := checkoutInput(cakeID, delivery)
	input.DateTime = qaFutureDate()
	return input
}

func qaConfirm(t *testing.T, input shop.Checkout, quoteID uuid.UUID) map[string]any {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatal(err)
	}
	body["quoteId"] = quoteID.String()
	return body
}

func qaQuoteFor(t *testing.T, f *contractFixture, token string, input shop.Checkout) qaQuote {
	t.Helper()
	before := time.Now()
	quote := decodeResponse[qaQuote](t, f.request("POST", "/api/v1/shop/orders/quote", token, input, ""), 200)
	if quote.QuoteID == uuid.Nil || len(quote.Items) != len(input.Items) {
		t.Fatalf("invalid quote: %+v", quote)
	}
	if quote.ExpiresAt.Before(before.Add(14*time.Minute)) || quote.ExpiresAt.After(time.Now().Add(16*time.Minute)) {
		t.Fatalf("quote expiry must be 15 minutes: %s", quote.ExpiresAt)
	}
	return quote
}

func qaExpectCode(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	result := decodeResponse[struct {
		Code        string `json:"code"`
		Message     string `json:"message"`
		FieldErrors []struct {
			Field   string `json:"field"`
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"fieldErrors"`
	}](t, response, status)
	if result.Code != code || result.Message == "" {
		t.Fatalf("error = %s, want code %s", response.Body.String(), code)
	}
	if code == "VALIDATION_ERROR" {
		if len(result.FieldErrors) != 1 || result.FieldErrors[0].Field != "dateTime" || result.FieldErrors[0].Code == "" {
			t.Fatalf("missing dateTime error detail: %s", response.Body.String())
		}
	}
}

func TestQACakeCreateIdempotency(t *testing.T) {
	f := newContractFixture(t)
	body := cakeInput()
	key := uuid.NewString()
	firstResponse := f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key)
	first := decodeResponse[shop.Cake](t, firstResponse, 201)
	for range 3 {
		retry := decodeResponse[shop.Cake](t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key), 201)
		if !reflect.DeepEqual(first, retry) {
			t.Fatal("retry created a duplicate cake or changed its original result")
		}
	}
	body["pricePerKg"] = 3400
	qaExpectCode(t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key), 409, "IDEMPOTENCY_CONFLICT")
	body["pricePerKg"] = 0
	qaExpectCode(t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key), 409, "IDEMPOTENCY_CONFLICT")
	body["pricePerKg"] = 3300
	decodeResponse[shop.Cake](t, f.request("PATCH", adminCakePath(first.ID), f.admin, map[string]int{"stock": 1}, ""), 200)
	expectStatus(t, f.request("DELETE", adminCakePath(first.ID), f.admin, nil, ""), 204)
	if retry := decodeResponse[shop.Cake](t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key), 201); !reflect.DeepEqual(first, retry) {
		t.Fatal("retry after edit/delete must return the saved creation response")
	}
	var count int
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM shop_cakes").Scan(&count); err != nil || count != 1 {
		t.Fatalf("cake count = %d, error = %v", count, err)
	}
	for _, invalid := range []string{"", "not-a-uuid", uuid.Nil.String()} {
		qaExpectCode(t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, invalid), 400, "INVALID_IDEMPOTENCY_KEY")
	}
	customer := f.register(t, "customer@example.com")
	expectStatus(t, f.request("POST", "/api/v1/shop/admin/cakes", customer.AccessToken, body, key), 403)
	expectStatus(t, f.request("POST", "/api/v1/shop/admin/cakes", "", body, key), 401)
}

func TestQACakeCreateConcurrentRetries(t *testing.T) {
	f := newContractFixture(t)
	body, key := cakeInput(), uuid.NewString()
	const attempts = 12
	responses := make([]*httptest.ResponseRecorder, attempts)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range attempts {
		group.Go(func() {
			<-start
			responses[i] = f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key)
		})
	}
	close(start)
	group.Wait()
	first := decodeResponse[shop.Cake](t, responses[0], 201)
	for _, response := range responses[1:] {
		if got := decodeResponse[shop.Cake](t, response, 201); !reflect.DeepEqual(got, first) {
			t.Fatal("concurrent retry created a different cake")
		}
	}
	var count int
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM shop_cakes").Scan(&count); err != nil || count != 1 {
		t.Fatalf("cake count = %d, error = %v", count, err)
	}
}

func TestQADateValidation(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	cake := f.createCake(t, cakeInput())
	for _, tt := range []struct {
		name, date string
	}{
		{name: "empty", date: ""},
		{name: "free text", date: "вчера в полночь"},
		{name: "impossible date", date: "2027-02-30T12:00:00+03:00"},
		{name: "missing timezone", date: "2099-12-03T12:00:00"},
		{name: "past", date: "2020-12-03T12:00:00+03:00"},
		{name: "before opening", date: strings.Replace(qaFutureDate(), "T12:00:00", "T08:59:59", 1)},
		{name: "at closing", date: strings.Replace(qaFutureDate(), "T12:00:00", "T21:00:00", 1)},
		{name: "not Moscow wall clock", date: strings.Replace(qaFutureDate(), "T12:00:00+03:00", "T20:00:00Z", 1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input := qaInput(cake.ID, false)
			input.DateTime = tt.date
			qaExpectCode(t, f.request("POST", "/api/v1/shop/orders/quote", customer.AccessToken, input, ""), 400, "VALIDATION_ERROR")
		})
	}
	input := qaInput(cake.ID, false)
	input.DateTime = strings.Replace(qaFutureDate(), "T12:00:00+03:00", "T06:00:00Z", 1)
	quote := qaQuoteFor(t, f, customer.AccessToken, input)
	order := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, qaConfirm(t, input, quote.QuoteID), uuid.NewString()), 201)
	if !strings.HasSuffix(order.DateTime, "T09:00:00+03:00") {
		t.Fatalf("dateTime must be canonical Moscow time: %s", order.DateTime)
	}
}

func TestQAQuoteNoInventoryMutationAndConfirmation(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	cake := f.createCake(t, cakeInput())
	input := qaInput(cake.ID, true)
	before := decodeResponse[shop.Cake](t, f.request("GET", adminCakePath(cake.ID), f.admin, nil, ""), 200)
	quote := qaQuoteFor(t, f, customer.AccessToken, input)
	if quote.Subtotal != 4950 || quote.Discount != 743 || quote.DeliveryFee != 300 || quote.Total != 4507 {
		t.Fatalf("quote calculation = %+v", quote)
	}
	if quote.Items[0].SaleUnit == nil || *quote.Items[0].SaleUnit != "KG" || quote.Items[0].UnitPrice != 4950 {
		t.Fatalf("quote item = %+v", quote.Items[0])
	}
	after := decodeResponse[shop.Cake](t, f.request("GET", adminCakePath(cake.ID), f.admin, nil, ""), 200)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("quote changed cake/stock")
	}
	var count int
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM shop_orders").Scan(&count); err != nil || count != 0 {
		t.Fatalf("quote created orders: count=%d error=%v", count, err)
	}
	body, key := qaConfirm(t, input, quote.QuoteID), uuid.NewString()
	order := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, body, key), 201)
	if order.Subtotal != quote.Subtotal || order.Discount != quote.Discount || order.DeliveryFee != quote.DeliveryFee || order.Total != quote.Total {
		t.Fatalf("confirmation changed quoted amount: %+v", order)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE shop_order_quotes SET
		created_at = clock_timestamp() - interval '16 minutes', expires_at = clock_timestamp() - interval '1 minute'
		WHERE id = $1`, quote.QuoteID); err != nil {
		t.Fatal(err)
	}
	decodeResponse[shop.Cake](t, f.request("PATCH", adminCakePath(cake.ID), f.admin, map[string]int{"stock": 0}, ""), 200)
	retry := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, body, key), 201)
	if !reflect.DeepEqual(order, retry) {
		t.Fatal("successful retry must ignore expired quote/current stock")
	}
	body["specialRequest"] = "changed after success"
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, body, key), 409, "IDEMPOTENCY_CONFLICT")
}

func TestQAQuoteOwnershipContentExpiryAndPrices(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	other := f.register(t, "other@example.com")
	cake := f.createCake(t, cakeInput())
	input := qaInput(cake.ID, true)
	quote := qaQuoteFor(t, f, customer.AccessToken, input)
	body := qaConfirm(t, input, quote.QuoteID)
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", other.AccessToken, body, uuid.NewString()), 404, "QUOTE_NOT_FOUND")
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, input, uuid.NewString()), 400, "QUOTE_REQUIRED")
	changed := qaConfirm(t, input, quote.QuoteID)
	changed["address"] = "Other address"
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, changed, uuid.NewString()), 409, "QUOTE_MISMATCH")
	for field, value := range map[string]any{
		"customerName": "Changed name", "phone": "+7 999 111-22-33", "isDelivery": false,
		"specialRequest": "Changed instructions", "dateTime": strings.Replace(qaFutureDate(), "T12:", "T13:", 1),
		"items": []shop.CartItem{{CakeID: cake.ID, WeightKg: 2, Quantity: 1}},
	} {
		t.Run("mismatched "+field, func(t *testing.T) {
			changed := qaConfirm(t, input, quote.QuoteID)
			changed[field] = value
			qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, changed, uuid.NewString()), 409, "QUOTE_MISMATCH")
		})
	}
	changed = qaConfirm(t, input, quote.QuoteID)
	changed["total"] = 1
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, changed, uuid.NewString()), 400, "INVALID_REQUEST")
	replacement := cakeInput()
	replacement["pricePerKg"] = 4000
	decodeResponse[shop.Cake](t, f.request("PUT", adminCakePath(cake.ID), f.admin, replacement, ""), 200)
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, body, uuid.NewString()), 409, "QUOTE_CHANGED")
	newQuote := qaQuoteFor(t, f, customer.AccessToken, input)
	if _, err := f.pool.Exec(t.Context(), `UPDATE shop_order_quotes SET
		created_at = clock_timestamp() - interval '16 minutes', expires_at = clock_timestamp() - interval '1 minute'
		WHERE id = $1`, newQuote.QuoteID); err != nil {
		t.Fatal(err)
	}
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, qaConfirm(t, input, newQuote.QuoteID), uuid.NewString()), 409, "QUOTE_EXPIRED")
	var count, stock int
	if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM shop_orders").Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected confirmation created an order: %d, %v", count, err)
	}
	if err := f.pool.QueryRow(t.Context(), "SELECT stock FROM shop_cakes WHERE id = $1", cake.ID).Scan(&stock); err != nil || stock != 10 {
		t.Fatalf("rejected confirmation changed stock: %d, %v", stock, err)
	}
}

func TestQAOrderSaleUnitSnapshot(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	body := cakeInput()
	body["isPerPiece"] = true
	cake := f.createCake(t, body)
	input := qaInput(cake.ID, false)
	quote := qaQuoteFor(t, f, customer.AccessToken, input)
	orderResponse := f.request("POST", "/api/v1/shop/orders", customer.AccessToken, qaConfirm(t, input, quote.QuoteID), uuid.NewString())
	order := decodeResponse[shop.Order](t, orderResponse, 201)
	var snapshot struct {
		Items []qaItem `json:"items"`
	}
	if err := json.Unmarshal(orderResponse.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Items[0].SaleUnit == nil || *snapshot.Items[0].SaleUnit != "PIECE" || snapshot.Items[0].WeightKg != 1 {
		t.Fatalf("piece snapshot lost: %s", orderResponse.Body.String())
	}
	body["isPerPiece"], body["pricePerKg"], body["nameEn"], body["nameRu"] = false, 9000, "Changed", "Изменено"
	decodeResponse[shop.Cake](t, f.request("PUT", adminCakePath(cake.ID), f.admin, body, ""), 200)
	expectStatus(t, f.request("DELETE", adminCakePath(cake.ID), f.admin, nil, ""), 204)
	for _, path := range []string{orderPath(order.ID), adminOrderPath(order.ID)} {
		token := customer.AccessToken
		if strings.Contains(path, "/admin/") {
			token = f.admin
		}
		history := f.request("GET", path, token, nil, "")
		expectStatus(t, history, 200)
		var got struct {
			Items []qaItem `json:"items"`
		}
		if err := json.Unmarshal(history.Body.Bytes(), &got); err != nil || !reflect.DeepEqual(got.Items, snapshot.Items) {
			t.Fatalf("snapshot changed: %s, error %v", history.Body.String(), err)
		}
	}
}

func TestQAQuoteDiscountsDeliveryAndStock(t *testing.T) {
	for _, tt := range []struct {
		name                     string
		price, threshold         int64
		weight                   float64
		quantity                 int
		promo, onPromo, perPiece bool
		subtotal, discount, fee  int64
	}{
		{name: "exact free delivery threshold before discount", price: 3500, threshold: 7000, weight: 2, quantity: 1, promo: true, onPromo: true, subtotal: 7000, discount: 1050},
		{name: "one ruble below free delivery threshold", price: 2333, threshold: 7000, weight: 1, quantity: 3, promo: true, onPromo: true, subtotal: 6999, discount: 1050, fee: 300},
		{name: "half ruble rounding per item", price: 101, threshold: 7000, weight: 1.5, quantity: 2, promo: true, onPromo: true, subtotal: 304, discount: 46, fee: 300},
		{name: "global promo off", price: 3300, threshold: 7000, weight: 1, quantity: 1, onPromo: true, subtotal: 3300, fee: 300},
		{name: "non promo item", price: 3300, threshold: 7000, weight: 1, quantity: 1, promo: true, subtotal: 3300, fee: 300},
		{name: "piece ignores weight", price: 101, threshold: 7000, weight: 2, quantity: 3, perPiece: true, subtotal: 303, fee: 300},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newContractFixture(t)
			customer := f.register(t, "customer@example.com")
			settings := decodeResponse[shop.Settings](t, f.request("GET", "/api/v1/shop/settings", "", nil, ""), 200)
			settings.PromoEnabled, settings.FreeDeliveryFrom = tt.promo, tt.threshold
			decodeResponse[shop.Settings](t, f.request("PUT", "/api/v1/shop/admin/settings", f.admin, settings, ""), 200)
			body := cakeInput()
			body["pricePerKg"], body["onPromo"], body["isPerPiece"], body["stock"] = tt.price, tt.onPromo, tt.perPiece, tt.quantity
			cake := f.createCake(t, body)
			input := qaInput(cake.ID, true)
			input.Items[0].WeightKg, input.Items[0].Quantity = tt.weight, tt.quantity
			quote := qaQuoteFor(t, f, customer.AccessToken, input)
			if quote.Subtotal != tt.subtotal || quote.Discount != tt.discount || quote.DeliveryFee != tt.fee || quote.Total != tt.subtotal+tt.fee-tt.discount {
				t.Fatalf("quote calculation = %+v", quote)
			}
			order := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, qaConfirm(t, input, quote.QuoteID), uuid.NewString()), 201)
			if order.Total != quote.Total || order.Subtotal != quote.Subtotal || order.Discount != quote.Discount || order.DeliveryFee != quote.DeliveryFee {
				t.Fatal("confirmed calculation differs from quote")
			}
			remaining := decodeResponse[shop.Cake](t, f.request("GET", adminCakePath(cake.ID), f.admin, nil, ""), 200)
			if remaining.Stock != 0 {
				t.Fatalf("stock must decrease by copies: %d", remaining.Stock)
			}
			qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, qaConfirm(t, input, quote.QuoteID), uuid.NewString()), 409, "OUT_OF_STOCK")
		})
	}
}

func TestQAQuoteRevalidatesCurrentState(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*testing.T, *contractFixture, shop.Cake)
		status int
		code   string
	}{
		{name: "stock consumed", status: 409, code: "OUT_OF_STOCK", change: func(t *testing.T, f *contractFixture, cake shop.Cake) {
			decodeResponse[shop.Cake](t, f.request("PATCH", adminCakePath(cake.ID), f.admin, map[string]int{"stock": 0}, ""), 200)
		}},
		{name: "cake disabled", status: 409, code: "OUT_OF_STOCK", change: func(t *testing.T, f *contractFixture, cake shop.Cake) {
			decodeResponse[shop.Cake](t, f.request("PATCH", adminCakePath(cake.ID), f.admin, map[string]bool{"available": false}, ""), 200)
		}},
		{name: "cake deleted", status: 404, code: "RESOURCE_NOT_FOUND", change: func(t *testing.T, f *contractFixture, cake shop.Cake) {
			expectStatus(t, f.request("DELETE", adminCakePath(cake.ID), f.admin, nil, ""), 204)
		}},
		{name: "unit changes with same amount", status: 409, code: "QUOTE_CHANGED", change: func(t *testing.T, f *contractFixture, cake shop.Cake) {
			body := cakeInput()
			body["isPerPiece"] = true
			decodeResponse[shop.Cake](t, f.request("PUT", adminCakePath(cake.ID), f.admin, body, ""), 200)
		}},
		{name: "name changes with same amount", status: 409, code: "QUOTE_CHANGED", change: func(t *testing.T, f *contractFixture, cake shop.Cake) {
			body := cakeInput()
			body["nameRu"] = "Другое название"
			decodeResponse[shop.Cake](t, f.request("PUT", adminCakePath(cake.ID), f.admin, body, ""), 200)
		}},
		{name: "delivery price changes", status: 409, code: "QUOTE_CHANGED", change: func(t *testing.T, f *contractFixture, _ shop.Cake) {
			settings := decodeResponse[shop.Settings](t, f.request("GET", "/api/v1/shop/settings", "", nil, ""), 200)
			settings.DeliveryFee++
			decodeResponse[shop.Settings](t, f.request("PUT", "/api/v1/shop/admin/settings", f.admin, settings, ""), 200)
		}},
		{name: "business hours change", status: 400, code: "VALIDATION_ERROR", change: func(t *testing.T, f *contractFixture, _ shop.Cake) {
			settings := decodeResponse[shop.Settings](t, f.request("GET", "/api/v1/shop/settings", "", nil, ""), 200)
			settings.OpenTime = "13:00"
			decodeResponse[shop.Settings](t, f.request("PUT", "/api/v1/shop/admin/settings", f.admin, settings, ""), 200)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newContractFixture(t)
			customer := f.register(t, "customer@example.com")
			cake := f.createCake(t, cakeInput())
			input := qaInput(cake.ID, true)
			input.Items[0].WeightKg = 1
			quote := qaQuoteFor(t, f, customer.AccessToken, input)
			tt.change(t, f, cake)
			qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, qaConfirm(t, input, quote.QuoteID), uuid.NewString()), tt.status, tt.code)
			var orders int
			if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM shop_orders").Scan(&orders); err != nil || orders != 0 {
				t.Fatalf("rejected quote created an order: %d, %v", orders, err)
			}
		})
	}
}

func TestQAQuoteRoleAndPriceInput(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	cake := f.createCake(t, cakeInput())
	input := qaInput(cake.ID, false)
	for _, tt := range []struct {
		token  string
		status int
		code   string
	}{
		{token: "", status: 401, code: "UNAUTHORIZED"},
		{token: f.admin, status: 403, code: "FORBIDDEN"},
	} {
		qaExpectCode(t, f.request("POST", "/api/v1/shop/orders/quote", tt.token, input, ""), tt.status, tt.code)
	}
	body := qaConfirm(t, input, uuid.New())
	delete(body, "quoteId")
	body["items"] = []map[string]any{{"cakeId": cake.ID.String(), "weightKg": 1, "quantity": 1, "unitPrice": 1}}
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders/quote", customer.AccessToken, body, ""), 400, "INVALID_REQUEST")
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, qaConfirm(t, input, uuid.New()), uuid.NewString()), 404, "QUOTE_NOT_FOUND")
}

func TestQACakeKeyScopesAndConcurrentBodyConflict(t *testing.T) {
	f := newContractFixture(t)
	otherID := uuid.New()
	_, err := f.pool.Exec(t.Context(), `INSERT INTO users (id, name, email, password_hash, role)
		SELECT $1, name, 'other-admin@example.com', password_hash, role FROM users WHERE id = $2`, otherID, f.adminUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	other := decodeResponse[inbound.AuthResult](t, f.request("POST", "/api/v1/auth/login", "", map[string]string{
		"email": "other-admin@example.com", "password": "AdminPassword123",
	}, ""), 200)
	key := uuid.NewString()
	first := decodeResponse[shop.Cake](t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, cakeInput(), key), 201)
	second := decodeResponse[shop.Cake](t, f.request("POST", "/api/v1/shop/admin/cakes", other.AccessToken, cakeInput(), key), 201)
	if first.ID == second.ID {
		t.Fatal("cake key must be scoped by actor")
	}
	// One racing body wins; the other must conflict, regardless of arrival order.
	key = uuid.NewString()
	start := make(chan struct{})
	responses := make([]*httptest.ResponseRecorder, 10)
	var group sync.WaitGroup
	for i := range responses {
		group.Go(func() {
			body := cakeInput()
			body["pricePerKg"] = 3300 + (i%2)*100
			<-start
			responses[i] = f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key)
		})
	}
	close(start)
	group.Wait()
	var savedID uuid.UUID
	success, conflict := 0, 0
	for _, response := range responses {
		if response.Code == 201 {
			success++
			cake := decodeResponse[shop.Cake](t, response, 201)
			if savedID == uuid.Nil {
				savedID = cake.ID
			}
			if savedID != cake.ID {
				t.Fatal("concurrent conflicting bodies created multiple cakes")
			}
			continue
		}
		conflict++
		qaExpectCode(t, response, 409, "IDEMPOTENCY_CONFLICT")
	}
	if success != 5 || conflict != 5 {
		t.Fatalf("concurrent outcomes: success=%d conflict=%d", success, conflict)
	}
}

func TestQAQuoteMixedPromoAndNoReservation(t *testing.T) {
	f := newContractFixture(t)
	customer := f.register(t, "customer@example.com")
	other := f.register(t, "other@example.com")
	body := cakeInput()
	body["pricePerKg"], body["stock"] = 1000, 2
	promo := f.createCake(t, body)
	body["onPromo"], body["stock"] = false, 1
	regular := f.createCake(t, body)
	input := qaInput(promo.ID, false)
	input.Items = []shop.CartItem{
		{CakeID: promo.ID, WeightKg: 1, Quantity: 2},
		{CakeID: regular.ID, WeightKg: 1, Quantity: 1},
	}
	quote := qaQuoteFor(t, f, customer.AccessToken, input)
	if quote.Subtotal != 3000 || quote.Discount != 300 || quote.Total != 2700 || quote.DeliveryFee != 0 {
		t.Fatalf("mixed promo quote = %+v", quote)
	}
	otherQuote := qaQuoteFor(t, f, other.AccessToken, input)
	decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, qaConfirm(t, input, quote.QuoteID), uuid.NewString()), 201)
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", other.AccessToken, qaConfirm(t, input, otherQuote.QuoteID), uuid.NewString()), 409, "OUT_OF_STOCK")
}
