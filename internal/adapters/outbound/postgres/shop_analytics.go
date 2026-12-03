package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/jackc/pgx/v5"
)

func (r *ShopRepository) ListCustomers(ctx context.Context, limit, offset int) ([]shop.Customer, error) {
	const query = `SELECT u.id, u.name, u.phone, count(o.id),
		COALESCE(sum(o.total) FILTER (WHERE o.status <> 'CANCELLED'), 0)::bigint
		FROM users u LEFT JOIN shop_orders o ON o.customer_id = u.id
		WHERE u.role = 'CUSTOMER' GROUP BY u.id ORDER BY count(o.id) DESC, u.id LIMIT $1 OFFSET $2`
	rows, err := r.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("listing shop customers: %w", err)
	}
	defer rows.Close()
	customers := make([]shop.Customer, 0)
	for rows.Next() {
		var customer shop.Customer
		if err := rows.Scan(&customer.ID, &customer.Name, &customer.Phone, &customer.OrdersCount, &customer.TotalSpent); err != nil {
			return nil, err
		}
		customers = append(customers, customer)
	}
	return customers, rows.Err()
}

func (r *ShopRepository) Analytics(ctx context.Context, now time.Time) (shop.Analytics, error) {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return shop.Analytics{}, err
	}
	local := now.In(location)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	firstDay := today.AddDate(0, 0, -6)
	tomorrow := today.AddDate(0, 0, 1)
	result := shop.Analytics{
		OrdersByStatus: map[shop.Status]int64{
			shop.New: 0, shop.Preparing: 0, shop.OutForDelivery: 0, shop.Completed: 0, shop.Cancelled: 0,
		},
		RevenueLast7Days: make([]shop.RevenueDay, 0, 7), BestSellers: []shop.BestSeller{},
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return shop.Analytics{}, err
	}
	defer rollbackShop(tx)
	const revenueQuery = `SELECT to_char(created_at AT TIME ZONE 'Europe/Moscow', 'YYYY-MM-DD'), sum(total)::bigint
		FROM shop_orders WHERE created_at >= $1 AND created_at < $2 AND status <> 'CANCELLED' GROUP BY 1`
	rows, err := tx.Query(ctx, revenueQuery, firstDay, tomorrow)
	if err != nil {
		return shop.Analytics{}, err
	}
	revenue := make(map[string]int64, 7)
	for rows.Next() {
		var date string
		var amount int64
		if err := rows.Scan(&date, &amount); err != nil {
			rows.Close()
			return shop.Analytics{}, err
		}
		revenue[date] = amount
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return shop.Analytics{}, err
	}
	for i := range 7 {
		date := firstDay.AddDate(0, 0, i).Format("2006-01-02")
		result.RevenueLast7Days = append(result.RevenueLast7Days, shop.RevenueDay{Date: date, Revenue: revenue[date]})
		result.WeekRevenue += revenue[date]
	}
	result.TodayRevenue = revenue[today.Format("2006-01-02")]
	rows, err = tx.Query(ctx, `SELECT status, count(*) FROM shop_orders GROUP BY status`)
	if err != nil {
		return shop.Analytics{}, err
	}
	for rows.Next() {
		var status shop.Status
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			rows.Close()
			return shop.Analytics{}, err
		}
		result.OrdersByStatus[status] = count
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return shop.Analytics{}, err
	}
	const bestQuery = `SELECT i.cake_id, (array_agg(i.name_en ORDER BY o.id DESC))[1],
		(array_agg(i.name_ru ORDER BY o.id DESC))[1], sum(i.quantity)::bigint
		FROM shop_order_items i JOIN shop_orders o ON o.id = i.order_id
		WHERE o.status <> 'CANCELLED' GROUP BY i.cake_id ORDER BY sum(i.quantity) DESC, i.cake_id LIMIT 5`
	rows, err = tx.Query(ctx, bestQuery)
	if err != nil {
		return shop.Analytics{}, err
	}
	for rows.Next() {
		var item shop.BestSeller
		if err := rows.Scan(&item.CakeID, &item.NameEn, &item.NameRu, &item.Quantity); err != nil {
			rows.Close()
			return shop.Analytics{}, err
		}
		result.BestSellers = append(result.BestSellers, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return shop.Analytics{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM shop_cakes WHERE NOT deleted AND available AND stock BETWEEN 1 AND 3`).Scan(&result.LowStockCount); err != nil {
		return shop.Analytics{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'CUSTOMER'`).Scan(&result.CustomersCount); err != nil {
		return shop.Analytics{}, err
	}
	return result, tx.Commit(ctx)
}
