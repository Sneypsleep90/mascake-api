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

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

func (r *OrderRepository) Create(ctx context.Context, order domain.Order) (domain.Order, error) {
	if err := order.Validate(); err != nil {
		return domain.Order{}, err
	}
	const query = `
		INSERT INTO orders (id, cake_id, customer_id, seller_id, price, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, cake_id, customer_id, seller_id, price, status, created_at`
	created, err := scanOrder(r.pool.QueryRow(
		ctx,
		query,
		order.ID,
		order.CakeID,
		order.CustomerID,
		order.SellerID,
		order.Price,
		string(order.Status),
		order.CreatedAt,
	))
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) && postgresError.Code == "23503" {
			switch postgresError.ConstraintName {
			case "fk_orders_cake_seller":
				return domain.Order{}, domain.ErrCakeNotFound
			case "fk_orders_customer", "fk_orders_seller":
				return domain.Order{}, domain.ErrUserNotFound
			}
		}
		return domain.Order{}, fmt.Errorf("inserting order: %w", err)
	}
	return created, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	const query = `
		SELECT id, cake_id, customer_id, seller_id, price, status, created_at
		FROM orders
		WHERE id = $1`
	order, err := scanOrder(r.pool.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, domain.ErrOrderNotFound
	}
	if err != nil {
		return domain.Order{}, fmt.Errorf("querying order by id: %w", err)
	}
	return order, nil
}

func (r *OrderRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.OrderStatus) (domain.Order, error) {
	if !status.Valid() {
		return domain.Order{}, domain.ErrInvalidOrderStatus
	}
	const query = `
		UPDATE orders
		SET status = $2
		WHERE id = $1
		RETURNING id, cake_id, customer_id, seller_id, price, status, created_at`
	order, err := scanOrder(r.pool.QueryRow(ctx, query, id, string(status)))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, domain.ErrOrderNotFound
	}
	if err != nil {
		return domain.Order{}, fmt.Errorf("updating order status: %w", err)
	}
	return order, nil
}

func (r *OrderRepository) ListByCustomerID(ctx context.Context, customerID uuid.UUID) ([]domain.Order, error) {
	const query = `
		SELECT id, cake_id, customer_id, seller_id, price, status, created_at
		FROM orders
		WHERE customer_id = $1
		ORDER BY created_at DESC, id`
	return r.list(ctx, query, customerID)
}

func (r *OrderRepository) ListBySellerID(ctx context.Context, sellerID uuid.UUID) ([]domain.Order, error) {
	const query = `
		SELECT id, cake_id, customer_id, seller_id, price, status, created_at
		FROM orders
		WHERE seller_id = $1
		ORDER BY created_at DESC, id`
	return r.list(ctx, query, sellerID)
}

func (r *OrderRepository) list(ctx context.Context, query string, userID uuid.UUID) ([]domain.Order, error) {
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("querying orders: %w", err)
	}
	defer rows.Close()

	orders := make([]domain.Order, 0)
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning order: %w", err)
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating orders: %w", err)
	}
	return orders, nil
}

func scanOrder(row rowScanner) (domain.Order, error) {
	var order domain.Order
	var status string
	err := row.Scan(
		&order.ID,
		&order.CakeID,
		&order.CustomerID,
		&order.SellerID,
		&order.Price,
		&status,
		&order.CreatedAt,
	)
	order.Status = domain.OrderStatus(status)
	return order, err
}

var _ outbound.OrderRepository = (*OrderRepository)(nil)
