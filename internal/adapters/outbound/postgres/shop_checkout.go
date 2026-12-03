package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *ShopRepository) Checkout(ctx context.Context, customerID, key uuid.UUID, input shop.Checkout) (shop.Order, error) {
	requestHash, err := shopRequestHash(input)
	if err != nil {
		return shop.Order{}, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return shop.Order{}, fmt.Errorf("starting checkout: %w", err)
	}
	defer rollbackShop(tx)
	// Serialize retries for the same customer/key before reading the saved result.
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, customerID.String()+":"+key.String())
	if err != nil {
		return shop.Order{}, fmt.Errorf("locking checkout key: %w", err)
	}
	var previousID int64
	var previousHash string
	err = tx.QueryRow(ctx, `SELECT id, request_hash FROM shop_orders WHERE customer_id = $1 AND idempotency_key = $2`, customerID, key).
		Scan(&previousID, &previousHash)
	if err == nil {
		if previousHash != requestHash {
			return shop.Order{}, shop.ErrIdempotencyConflict
		}
		order, err := getShopOrder(ctx, tx, previousID, customerID, false)
		if err != nil {
			return shop.Order{}, err
		}
		return order, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return shop.Order{}, fmt.Errorf("looking up checkout key: %w", err)
	}
	// All validation depending on today's rules/state follows the saved-result
	// lookup, including quote requirements and legacy free-text pickup dates.
	if err := input.Validate(); err != nil {
		return shop.Order{}, err
	}
	quote, err := loadCheckoutQuote(ctx, tx, customerID, input)
	if err != nil {
		return shop.Order{}, err
	}
	settings, err := scanShopSettings(tx.QueryRow(ctx, `SELECT `+shopSettingsColumns+` FROM shop_settings WHERE singleton FOR SHARE`))
	if err != nil {
		return shop.Order{}, fmt.Errorf("loading checkout settings: %w", err)
	}
	ids, demand := checkoutDemand(input)
	cakes, err := loadCheckoutCakes(ctx, tx, input, true)
	if err != nil {
		return shop.Order{}, err
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return shop.Order{}, err
	}
	// Use the time after acquiring locks, not transaction-start time: a blocked
	// request must not confirm a quote that expired while waiting for stock.
	if !now.Before(quote.expiresAt) {
		return shop.Order{}, shop.ErrQuoteExpired
	}
	input.DateTime, err = input.ValidateDateTime(now, settings)
	if err != nil {
		return shop.Order{}, err
	}
	order, err := shop.BuildOrder(input, cakes, settings)
	if err != nil {
		return shop.Order{}, err
	}
	if !quote.calculation.Matches(order) {
		return shop.Order{}, shop.ErrQuoteChanged
	}
	const insertOrder = `INSERT INTO shop_orders (customer_id, customer_name, phone, is_delivery, address,
		date_time, special_request, subtotal, delivery_fee, discount, total, idempotency_key, request_hash, quote_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING id, created_at`
	var createdAt time.Time
	err = tx.QueryRow(
		ctx, insertOrder, customerID, order.CustomerName, order.Phone, order.IsDelivery, order.Address,
		order.DateTime, order.SpecialRequest, order.Subtotal, order.DeliveryFee, order.Discount, order.Total, key, requestHash, input.QuoteID,
	).Scan(&order.ID, &createdAt)
	if err != nil {
		return shop.Order{}, fmt.Errorf("saving shop order: %w", err)
	}
	order.CreatedAt = createdAt.UnixMilli()
	for position, item := range order.Items {
		_, err = tx.Exec(
			ctx, `INSERT INTO shop_order_items (order_id, position, cake_id, name_en, name_ru, weight_kg, quantity, unit_price, sale_unit)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			order.ID, position, item.CakeID, item.Name, item.NameRu, item.WeightKg, item.Quantity, item.UnitPrice, item.SaleUnit,
		)
		if err != nil {
			return shop.Order{}, fmt.Errorf("saving shop order item: %w", err)
		}
	}
	for _, id := range ids {
		if _, err = tx.Exec(ctx, `UPDATE shop_cakes SET stock = stock - $2 WHERE id = $1`, id, demand[id]); err != nil {
			return shop.Order{}, fmt.Errorf("decreasing shop stock: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return shop.Order{}, fmt.Errorf("committing checkout: %w", err)
	}
	return order, nil
}

func checkoutDemand(input shop.Checkout) ([]uuid.UUID, map[uuid.UUID]int) {
	demand := make(map[uuid.UUID]int, len(input.Items))
	for _, item := range input.Items {
		demand[item.CakeID] += item.Quantity
	}
	ids := make([]uuid.UUID, 0, len(demand))
	for id := range demand {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	return ids, demand
}

func rollbackShop(tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = tx.Rollback(ctx)
}
