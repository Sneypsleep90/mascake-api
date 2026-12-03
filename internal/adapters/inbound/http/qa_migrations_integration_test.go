//go:build integration

package http_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestQAMigrationsPreserveLegacyOrdersAndRetries(t *testing.T) {
	f := newContractFixtureAtVersion(t, 202611270001)
	customer := f.register(t, "legacy@example.com")
	cakeID, key := uuid.New(), uuid.NewString()
	_, err := f.pool.Exec(t.Context(), `INSERT INTO shop_cakes
		(id, name_en, name_ru, category, price_per_kg, is_per_piece, stock)
		VALUES ($1, 'Current name', 'Текущее название', 'USUAL', 9000, true, 10)`, cakeID)
	if err != nil {
		t.Fatal(err)
	}
	// Exact pre-quote json.Marshal(Checkout) field order and values, including
	// free-text dateTime. A current-card backfill would guess PIECE incorrectly.
	legacyJSON := fmt.Sprintf(`{"customerName":"Legacy","phone":"+7 999 123-45-67","isDelivery":false,"address":"","dateTime":"вчера в полночь","specialRequest":"","items":[{"cakeId":"%s","weightKg":1,"quantity":1}]}`, cakeID)
	hash := sha256.Sum256([]byte(legacyJSON))
	requestHash := hex.EncodeToString(hash[:])
	var orderID int64
	err = f.pool.QueryRow(t.Context(), `INSERT INTO shop_orders
		(customer_id, customer_name, phone, is_delivery, date_time, subtotal, delivery_fee, discount, total, idempotency_key, request_hash)
		VALUES ($1, 'Legacy', '+7 999 123-45-67', false, 'вчера в полночь', 500, 0, 0, 500, $2, $3) RETURNING id`,
		customer.User.ID, key, requestHash).Scan(&orderID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.pool.Exec(t.Context(), `INSERT INTO shop_order_items
		(order_id, position, cake_id, name_en, name_ru, weight_kg, quantity, unit_price)
		VALUES ($1, 0, $2, 'Historical name', 'Историческое название', 1, 1, 500)`, orderID, cakeID)
	if err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDB(*f.pool.Config().ConnConfig)
	defer db.Close()
	for range 2 {
		if err := goose.UpContext(t.Context(), db, "."); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{orderPath(orderID), adminOrderPath(orderID), "/api/v1/shop/orders/my", "/api/v1/shop/admin/orders"} {
		token := customer.AccessToken
		if strings.Contains(path, "/admin/") {
			token = f.admin
		}
		response := f.request("GET", path, token, nil, "")
		expectStatus(t, response, 200)
		if !strings.Contains(response.Body.String(), `"saleUnit":null`) || !strings.Contains(response.Body.String(), "вчера в полночь") {
			t.Fatalf("legacy compatibility lost: %s", response.Body.String())
		}
	}
	for range 2 {
		order := decodeResponse[shop.Order](t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, json.RawMessage(legacyJSON), key), 201)
		if order.ID != orderID || order.Total != 500 || order.DateTime != "вчера в полночь" {
			t.Fatalf("legacy retry changed order: %+v", order)
		}
		item := order.Items[0]
		if item.SaleUnit != nil || item.Name != "Historical name" || item.UnitPrice != 500 {
			t.Fatalf("legacy snapshot was guessed/changed: %+v", item)
		}
	}
	qaExpectCode(t, f.request("POST", "/api/v1/shop/orders", customer.AccessToken, json.RawMessage(legacyJSON), uuid.NewString()), 400, "QUOTE_REQUIRED")
	var stock, accounts, orders int
	if err := f.pool.QueryRow(t.Context(), `SELECT stock, (SELECT count(*) FROM users), (SELECT count(*) FROM shop_orders)
		FROM shop_cakes WHERE id = $1`, cakeID).Scan(&stock, &accounts, &orders); err != nil {
		t.Fatal(err)
	}
	if stock != 10 || accounts != 2 || orders != 1 {
		t.Fatalf("migration/retry changed data: stock=%d accounts=%d orders=%d", stock, accounts, orders)
	}
	if _, err := f.pool.Exec(t.Context(), "UPDATE shop_order_items SET sale_unit = 'UNKNOWN' WHERE order_id = $1", orderID); err == nil {
		t.Fatal("invalid sale unit must be rejected by the database")
	}
}

func TestQACakeCreateRollsBackWhenReceiptCannotBeSaved(t *testing.T) {
	f := newContractFixture(t)
	if _, err := f.pool.Exec(t.Context(), `ALTER TABLE shop_idempotency_results
		ADD CONSTRAINT qa_fail_receipt CHECK (operation <> 'CREATE_CAKE')`); err != nil {
		t.Fatal(err)
	}
	body, key := cakeInput(), uuid.NewString()
	qaExpectCode(t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key), 500, "INTERNAL_ERROR")
	var cakes, receipts int
	if err := f.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM shop_cakes),
		(SELECT count(*) FROM shop_idempotency_results)`).Scan(&cakes, &receipts); err != nil {
		t.Fatal(err)
	}
	if cakes != 0 || receipts != 0 {
		t.Fatalf("non-atomic cake creation: cakes=%d receipts=%d", cakes, receipts)
	}
	if _, err := f.pool.Exec(t.Context(), `ALTER TABLE shop_idempotency_results DROP CONSTRAINT qa_fail_receipt`); err != nil {
		t.Fatal(err)
	}
	first := decodeResponse[shop.Cake](t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key), 201)
	if retry := decodeResponse[shop.Cake](t, f.request("POST", "/api/v1/shop/admin/cakes", f.admin, body, key), 201); retry.ID != first.ID {
		t.Fatal("retry after rolled-back creation made duplicates")
	}
}
