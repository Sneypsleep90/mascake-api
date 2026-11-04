package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CakeRepository struct {
	pool *pgxpool.Pool
}

func NewCakeRepository(pool *pgxpool.Pool) *CakeRepository {
	return &CakeRepository{pool: pool}
}

func (r *CakeRepository) Create(ctx context.Context, cake domain.Cake) (domain.Cake, error) {
	if err := cake.Validate(); err != nil {
		return domain.Cake{}, err
	}
	const query = `
		INSERT INTO cakes (id, seller_id, title, description, category, price, currency_code, image_url, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, seller_id, title, description, category, price, currency_code, image_url, created_at`
	created, err := scanCake(r.pool.QueryRow(
		ctx,
		query,
		cake.ID,
		cake.SellerID,
		cake.Title,
		cake.Description,
		cake.Category,
		cake.Price,
		cake.CurrencyCode,
		cake.ImageURL,
		cake.CreatedAt,
	))
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23503" && postgresError.ConstraintName == "fk_cakes_seller" {
			return domain.Cake{}, domain.ErrUserNotFound
		}
		return domain.Cake{}, fmt.Errorf("inserting cake: %w", err)
	}
	return created, nil
}

func (r *CakeRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Cake, error) {
	const query = `
		SELECT id, seller_id, title, description, category, price, currency_code, image_url, created_at
		FROM cakes
		WHERE id = $1`
	cake, err := scanCake(r.pool.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Cake{}, domain.ErrCakeNotFound
	}
	if err != nil {
		return domain.Cake{}, fmt.Errorf("querying cake by id: %w", err)
	}
	return cake, nil
}

func (r *CakeRepository) ListBySellerID(ctx context.Context, sellerID uuid.UUID) ([]domain.Cake, error) {
	const query = `
		SELECT id, seller_id, title, description, category, price, currency_code, image_url, created_at
		FROM cakes
		WHERE seller_id = $1
		ORDER BY created_at DESC, id`
	rows, err := r.pool.Query(ctx, query, sellerID)
	if err != nil {
		return nil, fmt.Errorf("querying cakes by seller: %w", err)
	}
	defer rows.Close()

	cakes := make([]domain.Cake, 0)
	for rows.Next() {
		cake, err := scanCake(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning cake: %w", err)
		}
		cakes = append(cakes, cake)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating cakes: %w", err)
	}
	return cakes, nil
}

func scanCake(row rowScanner) (domain.Cake, error) {
	var cake domain.Cake
	err := row.Scan(
		&cake.ID,
		&cake.SellerID,
		&cake.Title,
		&cake.Description,
		&cake.Category,
		&cake.Price,
		&cake.CurrencyCode,
		&cake.ImageURL,
		&cake.CreatedAt,
	)
	return cake, err
}

var _ outbound.CakeRepository = (*CakeRepository)(nil)
