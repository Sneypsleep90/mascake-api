package shop

import (
	"slices"
	"time"

	"github.com/google/uuid"
)

const QuoteTTL = 15 * time.Minute

type Quote struct {
	QuoteID     uuid.UUID   `json:"quoteId"`
	ExpiresAt   time.Time   `json:"expiresAt"`
	Items       []OrderItem `json:"items"`
	Subtotal    int64       `json:"subtotal"`
	DeliveryFee int64       `json:"deliveryFee"`
	Discount    int64       `json:"discount"`
	Total       int64       `json:"total"`
}

func NewQuote(order Order, now time.Time) Quote {
	return Quote{
		QuoteID: uuid.New(), ExpiresAt: now.Add(QuoteTTL), Items: order.Items,
		Subtotal: order.Subtotal, DeliveryFee: order.DeliveryFee,
		Discount: order.Discount, Total: order.Total,
	}
}

// Matches compares the effective calculation, including item snapshots. Stock is
// checked separately on confirmation; a quote neither reserves stock nor a price.
func (q Quote) Matches(order Order) bool {
	sameTotals := q.Subtotal == order.Subtotal && q.DeliveryFee == order.DeliveryFee &&
		q.Discount == order.Discount && q.Total == order.Total
	return sameTotals && slices.EqualFunc(q.Items, order.Items, func(a, b OrderItem) bool {
		if a.SaleUnit == nil || b.SaleUnit == nil || *a.SaleUnit != *b.SaleUnit {
			return false
		}
		// Compare remaining value fields without pointer identity.
		a.SaleUnit, b.SaleUnit = nil, nil
		return a == b
	})
}
