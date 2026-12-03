package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ShopRepository struct {
	pool *pgxpool.Pool
}

type shopDB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

const shopCakeColumns = `id, name_en, name_ru, category, price_per_kg, image_key, image_url,
	desc_en, desc_ru, tags, is_per_piece, available, stock, on_promo`

const shopSettingsColumns = `promo_enabled, discount_percent, delivery_fee, free_delivery_from,
	open_time, close_time, contact_phone`

func NewShopRepository(pool *pgxpool.Pool) *ShopRepository {
	return &ShopRepository{pool: pool}
}

func (r *ShopRepository) ListCakes(ctx context.Context, filter shop.CakeFilter) ([]shop.Cake, error) {
	const query = `SELECT ` + shopCakeColumns + ` FROM shop_cakes
		WHERE NOT deleted AND ($1 = '' OR name_en ILIKE '%' || $1 || '%' OR name_ru ILIKE '%' || $1 || '%'
			OR desc_en ILIKE '%' || $1 || '%' OR desc_ru ILIKE '%' || $1 || '%')
			AND ($2 = '' OR category = $2) AND ($3 = '' OR $3 = ANY(tags)) AND (NOT $4 OR on_promo)
		ORDER BY CASE WHEN $5 = 'price_asc' THEN price_per_kg END ASC,
			CASE WHEN $5 = 'price_desc' THEN price_per_kg END DESC, created_at DESC, id
		LIMIT $6 OFFSET $7`
	rows, err := r.pool.Query(
		ctx, query, filter.Query, filter.Category, filter.Tag, filter.Promo, filter.Sort, filter.Limit, filter.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("listing shop cakes: %w", err)
	}
	return collectShopCakes(rows)
}

func (r *ShopRepository) GetCake(ctx context.Context, id uuid.UUID) (shop.Cake, error) {
	cake, err := scanShopCake(r.pool.QueryRow(ctx, `SELECT `+shopCakeColumns+` FROM shop_cakes WHERE id = $1 AND NOT deleted`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return shop.Cake{}, domain.ErrCakeNotFound
	}
	return cake, err
}

func insertShopCake(ctx context.Context, db shopDB, cake shop.Cake) (shop.Cake, error) {
	const query = `INSERT INTO shop_cakes (` + shopCakeColumns + `)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING ` + shopCakeColumns
	return scanShopCake(db.QueryRow(ctx, query, shopCakeArgs(cake)...))
}

func (r *ShopRepository) UpdateCake(ctx context.Context, cake shop.Cake) (shop.Cake, error) {
	const query = `UPDATE shop_cakes SET name_en = $2, name_ru = $3, category = $4, price_per_kg = $5,
		image_key = $6, image_url = $7, desc_en = $8, desc_ru = $9, tags = $10, is_per_piece = $11,
		available = $12, stock = $13, on_promo = $14 WHERE id = $1 AND NOT deleted RETURNING ` + shopCakeColumns
	updated, err := scanShopCake(r.pool.QueryRow(ctx, query, shopCakeArgs(cake)...))
	if errors.Is(err, pgx.ErrNoRows) {
		return shop.Cake{}, domain.ErrCakeNotFound
	}
	return updated, err
}

func (r *ShopRepository) DeleteCake(ctx context.Context, id uuid.UUID) error {
	result, err := r.pool.Exec(ctx, `UPDATE shop_cakes SET deleted = TRUE, available = FALSE WHERE id = $1 AND NOT deleted`, id)
	if err != nil {
		return fmt.Errorf("deleting shop cake: %w", err)
	}
	if result.RowsAffected() == 0 {
		return domain.ErrCakeNotFound
	}
	return nil
}

func (r *ShopRepository) PatchCake(ctx context.Context, id uuid.UUID, patch shop.CakePatch) (shop.Cake, error) {
	const query = `UPDATE shop_cakes SET available = COALESCE($2, available), on_promo = COALESCE($3, on_promo),
		stock = COALESCE($4, stock) WHERE id = $1 AND NOT deleted RETURNING ` + shopCakeColumns
	cake, err := scanShopCake(r.pool.QueryRow(ctx, query, id, patch.Available, patch.OnPromo, patch.Stock))
	if errors.Is(err, pgx.ErrNoRows) {
		return shop.Cake{}, domain.ErrCakeNotFound
	}
	return cake, err
}

func (r *ShopRepository) GetSettings(ctx context.Context) (shop.Settings, error) {
	return scanShopSettings(r.pool.QueryRow(ctx, `SELECT `+shopSettingsColumns+` FROM shop_settings WHERE singleton`))
}

func (r *ShopRepository) UpdateSettings(ctx context.Context, settings shop.Settings) (shop.Settings, error) {
	const query = `UPDATE shop_settings SET promo_enabled = $1, discount_percent = $2, delivery_fee = $3,
		free_delivery_from = $4, open_time = $5, close_time = $6, contact_phone = $7 WHERE singleton
		RETURNING ` + shopSettingsColumns
	return scanShopSettings(r.pool.QueryRow(
		ctx, query, settings.PromoEnabled, settings.DiscountPercent, settings.DeliveryFee,
		settings.FreeDeliveryFrom, settings.OpenTime, settings.CloseTime, settings.ContactPhone,
	))
}

func scanShopCake(row rowScanner) (shop.Cake, error) {
	var cake shop.Cake
	err := row.Scan(
		&cake.ID, &cake.NameEn, &cake.NameRu, &cake.Category, &cake.PricePerKg, &cake.ImageKey,
		&cake.ImageURL, &cake.DescEn, &cake.DescRu, &cake.Tags, &cake.IsPerPiece, &cake.Available, &cake.Stock, &cake.OnPromo,
	)
	if cake.Tags == nil {
		cake.Tags = []string{}
	}
	return cake, err
}

func collectShopCakes(rows pgx.Rows) ([]shop.Cake, error) {
	defer rows.Close()
	cakes := make([]shop.Cake, 0)
	for rows.Next() {
		cake, err := scanShopCake(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning shop cake: %w", err)
		}
		cakes = append(cakes, cake)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading shop cakes: %w", err)
	}
	return cakes, nil
}

func shopCakeArgs(c shop.Cake) []any {
	return []any{
		c.ID, c.NameEn, c.NameRu, c.Category, c.PricePerKg, c.ImageKey, c.ImageURL,
		c.DescEn, c.DescRu, c.Tags, c.IsPerPiece, c.Available, c.Stock, c.OnPromo,
	}
}

func scanShopSettings(row rowScanner) (shop.Settings, error) {
	var settings shop.Settings
	err := row.Scan(
		&settings.PromoEnabled, &settings.DiscountPercent, &settings.DeliveryFee, &settings.FreeDeliveryFrom,
		&settings.OpenTime, &settings.CloseTime, &settings.ContactPhone,
	)
	return settings, err
}

var _ outbound.ShopRepository = (*ShopRepository)(nil)

// SeedCakes inserts absent seed IDs and fills empty photo URLs on live cards.
// Existing stock, admin edits, custom photos and soft deletions are preserved.
func (r *ShopRepository) SeedCakes(ctx context.Context, cakes []shop.Cake) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer rollbackShop(tx)
	var count int64
	for _, cake := range cakes {
		if err := cake.Validate(); err != nil {
			return 0, fmt.Errorf("invalid seed cake %s: %w", cake.ID, err)
		}
		const query = `INSERT INTO shop_cakes (` + shopCakeColumns + `)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) ON CONFLICT (id) DO NOTHING`
		result, err := tx.Exec(ctx, query, shopCakeArgs(cake)...)
		if err != nil {
			return 0, err
		}
		count += result.RowsAffected()
		if cake.ImageURL != "" {
			_, err := tx.Exec(ctx, `UPDATE shop_cakes SET image_url = $2
				WHERE id = $1 AND NOT deleted AND image_url = ''`, cake.ID, cake.ImageURL)
			if err != nil {
				return 0, fmt.Errorf("filling seed cake photo: %w", err)
			}
		}
	}
	return count, tx.Commit(ctx)
}
