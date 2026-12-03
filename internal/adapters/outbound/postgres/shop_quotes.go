package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func quoteContentsHash(input shop.Checkout) (string, error) {
	input.QuoteID = nil
	return shopRequestHash(input)
}

func (r *ShopRepository) Quote(ctx context.Context, customerID uuid.UUID, input shop.Checkout) (shop.Quote, error) {
	if err := input.Validate(); err != nil {
		return shop.Quote{}, err
	}
	requestHash, err := quoteContentsHash(input)
	if err != nil {
		return shop.Quote{}, err
	}
	// All catalog/settings reads see one snapshot. No inventory row locks,
	// updates, reservations, or order inserts are performed by this transaction.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return shop.Quote{}, fmt.Errorf("starting quote: %w", err)
	}
	defer rollbackShop(tx)
	settings, err := scanShopSettings(tx.QueryRow(ctx, `SELECT `+shopSettingsColumns+` FROM shop_settings WHERE singleton`))
	if err != nil {
		return shop.Quote{}, fmt.Errorf("loading quote settings: %w", err)
	}
	cakes, err := loadCheckoutCakes(ctx, tx, input, false)
	if err != nil {
		return shop.Quote{}, err
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return shop.Quote{}, err
	}
	input.DateTime, err = input.ValidateDateTime(now, settings)
	if err != nil {
		return shop.Quote{}, err
	}
	order, err := shop.BuildOrder(input, cakes, settings)
	if err != nil {
		return shop.Quote{}, err
	}
	quote := shop.NewQuote(order, now.UTC())
	calculation, err := json.Marshal(quote)
	if err != nil {
		return shop.Quote{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO shop_order_quotes
		(id, customer_id, request_hash, calculation, created_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		quote.QuoteID, customerID, requestHash, calculation, now, quote.ExpiresAt)
	if err != nil {
		return shop.Quote{}, fmt.Errorf("saving quote: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return shop.Quote{}, fmt.Errorf("committing quote: %w", err)
	}
	return quote, nil
}

type storedShopQuote struct {
	calculation shop.Quote
	expiresAt   time.Time
}

func loadCheckoutQuote(ctx context.Context, tx pgx.Tx, customerID uuid.UUID, input shop.Checkout) (storedShopQuote, error) {
	if input.QuoteID == nil || *input.QuoteID == uuid.Nil {
		return storedShopQuote{}, shop.ErrQuoteRequired
	}
	var requestHash string
	var calculation []byte
	var quote storedShopQuote
	err := tx.QueryRow(ctx, `SELECT request_hash, calculation, expires_at FROM shop_order_quotes
		WHERE id = $1 AND customer_id = $2 FOR SHARE`, *input.QuoteID, customerID).
		Scan(&requestHash, &calculation, &quote.expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return storedShopQuote{}, shop.ErrQuoteNotFound
	}
	if err != nil {
		return storedShopQuote{}, fmt.Errorf("loading checkout quote: %w", err)
	}
	currentHash, err := quoteContentsHash(input)
	if err != nil {
		return storedShopQuote{}, err
	}
	if currentHash != requestHash {
		return storedShopQuote{}, shop.ErrQuoteMismatch
	}
	if err := json.Unmarshal(calculation, &quote.calculation); err != nil {
		return storedShopQuote{}, fmt.Errorf("decoding quote calculation: %w", err)
	}
	return quote, nil
}

func loadCheckoutCakes(ctx context.Context, tx pgx.Tx, input shop.Checkout, lock bool) ([]shop.Cake, error) {
	ids, _ := checkoutDemand(input)
	query := `SELECT ` + shopCakeColumns + ` FROM shop_cakes WHERE id = ANY($1) AND NOT deleted ORDER BY id`
	if lock {
		query += ` FOR UPDATE`
	}
	rows, err := tx.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("loading checkout cakes: %w", err)
	}
	return collectShopCakes(rows)
}
