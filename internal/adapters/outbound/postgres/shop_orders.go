package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const shopOrderColumns = `id, customer_name, phone, is_delivery, address, date_time,
	special_request, subtotal, delivery_fee, discount, total, status, created_at`

func (r *ShopRepository) ListOrders(ctx context.Context, customerID uuid.UUID, f shop.OrderFilter) ([]shop.Order, error) {
	const query = `SELECT ` + shopOrderColumns + ` FROM shop_orders
		WHERE ($1::uuid = '00000000-0000-0000-0000-000000000000' OR customer_id = $1)
			AND ($2 = '' OR status = $2)
			AND ($3::bigint = 0 OR created_at >= to_timestamp($3::double precision / 1000))
			AND ($4::bigint = 0 OR created_at < to_timestamp($4::double precision / 1000))
		ORDER BY created_at DESC, id DESC LIMIT $5 OFFSET $6`
	rows, err := r.pool.Query(ctx, query, customerID, f.Status, f.From, f.To, f.Limit, f.Offset)
	if err != nil {
		return nil, fmt.Errorf("listing shop orders: %w", err)
	}
	orders := make([]shop.Order, 0)
	for rows.Next() {
		order, err := scanShopOrder(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		orders = append(orders, order)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := fillShopItems(ctx, r.pool, orders); err != nil {
		return nil, err
	}
	return orders, nil
}

func (r *ShopRepository) GetOrder(ctx context.Context, id int64, customerID uuid.UUID) (shop.Order, error) {
	return getShopOrder(ctx, r.pool, id, customerID, false)
}

func getShopOrder(ctx context.Context, db shopDB, id int64, customerID uuid.UUID, lock bool) (shop.Order, error) {
	query := `SELECT ` + shopOrderColumns + ` FROM shop_orders WHERE id = $1
		AND ($2::uuid = '00000000-0000-0000-0000-000000000000' OR customer_id = $2)`
	if lock {
		query += ` FOR UPDATE`
	}
	order, err := scanShopOrder(db.QueryRow(ctx, query, id, customerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return shop.Order{}, domain.ErrOrderNotFound
	}
	if err != nil {
		return shop.Order{}, fmt.Errorf("loading shop order: %w", err)
	}
	orders := []shop.Order{order}
	if err := fillShopItems(ctx, db, orders); err != nil {
		return shop.Order{}, err
	}
	return orders[0], nil
}

func (r *ShopRepository) ChangeStatus(ctx context.Context, id int64, next shop.Status) (shop.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return shop.Order{}, err
	}
	defer rollbackShop(tx)
	order, err := getShopOrder(ctx, tx, id, uuid.Nil, true)
	if err != nil {
		return shop.Order{}, err
	}
	if order.Status == next {
		return order, tx.Commit(ctx)
	}
	invalidDelivery := order.IsDelivery && order.Status == shop.Preparing && next == shop.Completed
	invalidPickup := !order.IsDelivery && next == shop.OutForDelivery
	if !order.Status.CanTransition(next) || invalidDelivery || invalidPickup {
		return shop.Order{}, domain.ErrInvalidOrderTransition
	}
	if next == shop.Cancelled {
		input := shop.Checkout{Items: make([]shop.CartItem, 0, len(order.Items))}
		for _, item := range order.Items {
			input.Items = append(input.Items, shop.CartItem{CakeID: item.CakeID, Quantity: item.Quantity})
		}
		ids, demand := checkoutDemand(input)
		rows, err := tx.Query(ctx, `SELECT id FROM shop_cakes WHERE id = ANY($1) ORDER BY id FOR UPDATE`, ids)
		if err != nil {
			return shop.Order{}, err
		}
		// Consume all rows so every row lock is acquired before updating stock.
		for rows.Next() {
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return shop.Order{}, err
		}
		for _, cakeID := range ids {
			if _, err := tx.Exec(ctx, `UPDATE shop_cakes SET stock = stock + $2 WHERE id = $1`, cakeID, demand[cakeID]); err != nil {
				return shop.Order{}, fmt.Errorf("restoring shop stock: %w", err)
			}
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE shop_orders SET status = $2 WHERE id = $1`, id, next); err != nil {
		return shop.Order{}, err
	}
	order.Status = next
	return order, tx.Commit(ctx)
}

func scanShopOrder(row rowScanner) (shop.Order, error) {
	var order shop.Order
	var createdAt time.Time
	err := row.Scan(
		&order.ID, &order.CustomerName, &order.Phone, &order.IsDelivery, &order.Address, &order.DateTime,
		&order.SpecialRequest, &order.Subtotal, &order.DeliveryFee, &order.Discount, &order.Total, &order.Status, &createdAt,
	)
	order.CreatedAt = createdAt.UnixMilli()
	order.Items = []shop.OrderItem{}
	return order, err
}

func fillShopItems(ctx context.Context, db shopDB, orders []shop.Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(orders))
	index := make(map[int64]int, len(orders))
	for i, order := range orders {
		ids = append(ids, order.ID)
		index[order.ID] = i
	}
	const query = `SELECT order_id, cake_id, name_en, name_ru, weight_kg, quantity, unit_price, sale_unit
		FROM shop_order_items WHERE order_id = ANY($1) ORDER BY order_id, position`
	rows, err := db.Query(ctx, query, ids)
	if err != nil {
		return fmt.Errorf("listing shop order items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var orderID int64
		var item shop.OrderItem
		if err := rows.Scan(
			&orderID, &item.CakeID, &item.Name, &item.NameRu, &item.WeightKg, &item.Quantity, &item.UnitPrice, &item.SaleUnit,
		); err != nil {
			return fmt.Errorf("scanning shop order item: %w", err)
		}
		i := index[orderID]
		orders[i].Items = append(orders[i].Items, item)
	}
	return rows.Err()
}
