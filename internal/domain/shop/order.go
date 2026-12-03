package shop

import (
	"errors"
	"strings"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/google/uuid"
)

var (
	ErrOutOfStock          = errors.New("cake is unavailable or insufficient stock")
	ErrIdempotencyConflict = errors.New("idempotency key already used for another checkout")
	ErrQuoteRequired       = errors.New("quoteId is required; request and confirm a quote first")
	ErrQuoteNotFound       = errors.New("quote not found")
	ErrQuoteMismatch       = errors.New("quote does not match the order contents")
	ErrQuoteExpired        = errors.New("quote has expired; request a new quote")
	ErrQuoteChanged        = errors.New("quote calculation has changed; request and confirm a new quote")
)

type Status string

const (
	New            Status = "NEW"
	Preparing      Status = "PREPARING"
	OutForDelivery Status = "OUT_FOR_DELIVERY"
	Completed      Status = "COMPLETED"
	Cancelled      Status = "CANCELLED"
)

func (s Status) Valid() bool {
	return s == New || s == Preparing || s == OutForDelivery || s == Completed || s == Cancelled
}

func (s Status) CanTransition(next Status) bool {
	if next == Cancelled {
		return s == New || s == Preparing || s == OutForDelivery
	}
	switch s {
	case New:
		return next == Preparing
	case Preparing:
		return next == OutForDelivery || next == Completed
	case OutForDelivery:
		return next == Completed
	default:
		return false
	}
}

type CartItem struct {
	CakeID   uuid.UUID `json:"cakeId"`
	WeightKg float64   `json:"weightKg"`
	Quantity int       `json:"quantity"`
}

type Checkout struct {
	CustomerName   string     `json:"customerName"`
	Phone          string     `json:"phone"`
	IsDelivery     bool       `json:"isDelivery"`
	Address        string     `json:"address"`
	DateTime       string     `json:"dateTime"`
	SpecialRequest string     `json:"specialRequest"`
	Items          []CartItem `json:"items"`
	// A pointer with omitempty preserves the exact pre-quote JSON/hash on legacy retries.
	QuoteID *uuid.UUID `json:"quoteId,omitempty"`
}

func (c Checkout) Validate() error {
	validName := strings.TrimSpace(c.CustomerName) != "" && len(c.CustomerName) <= 500
	validDate := strings.TrimSpace(c.DateTime) != "" && len(c.DateTime) <= 200
	if !validDate {
		return dateTimeError("INVALID_DATETIME", "Укажите дату и время получения в формате RFC3339 с часовым смещением")
	}
	validAddress := len(c.Address) <= 2000 && (!c.IsDelivery || strings.TrimSpace(c.Address) != "")
	if !validName || !validAddress || !ValidPhone(c.Phone) {
		return domain.ErrInvalidInput
	}
	if len(c.Items) == 0 || len(c.Items) > 100 || len(c.SpecialRequest) > 5000 {
		return domain.ErrInvalidInput
	}
	for _, item := range c.Items {
		validWeight := item.WeightKg == 1 || item.WeightKg == 1.5 || item.WeightKg == 2
		validQuantity := item.Quantity >= 1 && item.Quantity <= 100
		if item.CakeID == uuid.Nil || !validWeight || !validQuantity {
			return domain.ErrInvalidInput
		}
	}
	return nil
}

type SaleUnit string

const (
	SaleUnitKG    SaleUnit = "KG"
	SaleUnitPiece SaleUnit = "PIECE"
)

type OrderItem struct {
	CakeID    uuid.UUID `json:"cakeId"`
	Name      string    `json:"name"`
	NameRu    string    `json:"nameRu"`
	WeightKg  float64   `json:"weightKg"`
	Quantity  int       `json:"quantity"`
	UnitPrice int64     `json:"unitPrice"`
	SaleUnit  *SaleUnit `json:"saleUnit"`
}

type Order struct {
	ID             int64       `json:"id"`
	CustomerName   string      `json:"customerName"`
	Phone          string      `json:"phone"`
	IsDelivery     bool        `json:"isDelivery"`
	Address        string      `json:"address"`
	DateTime       string      `json:"dateTime"`
	SpecialRequest string      `json:"specialRequest"`
	Items          []OrderItem `json:"items"`
	Subtotal       int64       `json:"subtotal"`
	DeliveryFee    int64       `json:"deliveryFee"`
	Discount       int64       `json:"discount"`
	Total          int64       `json:"total"`
	Status         Status      `json:"status"`
	CreatedAt      int64       `json:"createdAt"`
}

// BuildOrder uses only server-owned prices and settings. Prices are whole RUB;
// positive half-ruble amounts round up, matching Android's roundToInt.
func BuildOrder(input Checkout, cakes []Cake, settings Settings) (Order, error) {
	if err := input.Validate(); err != nil {
		return Order{}, err
	}
	byID := make(map[uuid.UUID]Cake, len(cakes))
	for _, cake := range cakes {
		byID[cake.ID] = cake
	}
	demand := make(map[uuid.UUID]int, len(cakes))
	order := Order{
		CustomerName: strings.TrimSpace(input.CustomerName), Phone: strings.TrimSpace(input.Phone),
		IsDelivery: input.IsDelivery, DateTime: strings.TrimSpace(input.DateTime),
		SpecialRequest: strings.TrimSpace(input.SpecialRequest), Status: New,
		Items: make([]OrderItem, 0, len(input.Items)),
	}
	if input.IsDelivery {
		order.Address = strings.TrimSpace(input.Address)
	}
	var promoTotal int64
	for _, item := range input.Items {
		cake, ok := byID[item.CakeID]
		if !ok {
			return Order{}, domain.ErrCakeNotFound
		}
		demand[cake.ID] += item.Quantity
		if !cake.Available || cake.Stock < demand[cake.ID] {
			return Order{}, ErrOutOfStock
		}
		// Supported weights are exact half-kilos; avoid floating-point money.
		halfKilos := int64(item.WeightKg * 2)
		price := (cake.PricePerKg*halfKilos + 1) / 2
		weight := item.WeightKg
		unit := SaleUnitKG
		if cake.IsPerPiece {
			price = cake.PricePerKg
			weight = 1
			unit = SaleUnitPiece
		}
		lineTotal := price * int64(item.Quantity)
		order.Subtotal += lineTotal
		if cake.OnPromo {
			promoTotal += lineTotal
		}
		order.Items = append(order.Items, OrderItem{
			CakeID: cake.ID, Name: cake.NameEn, NameRu: cake.NameRu,
			WeightKg: weight, Quantity: item.Quantity, UnitPrice: price, SaleUnit: &unit,
		})
	}
	if settings.PromoEnabled {
		order.Discount = (promoTotal*settings.DiscountPercent + 50) / 100
	}
	if input.IsDelivery && order.Subtotal < settings.FreeDeliveryFrom {
		order.DeliveryFee = settings.DeliveryFee
	}
	order.Total = order.Subtotal + order.DeliveryFee - order.Discount
	return order, nil
}

type OrderFilter struct {
	Status Status
	From   int64
	To     int64
	Limit  int
	Offset int
}

type Customer struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Phone       string    `json:"phone"`
	OrdersCount int64     `json:"ordersCount"`
	TotalSpent  int64     `json:"totalSpent"`
}

type RevenueDay struct {
	Date    string `json:"date"`
	Revenue int64  `json:"revenue"`
}

type BestSeller struct {
	CakeID   uuid.UUID `json:"cakeId"`
	NameEn   string    `json:"nameEn"`
	NameRu   string    `json:"nameRu"`
	Quantity int64     `json:"quantity"`
}

type Analytics struct {
	TodayRevenue     int64            `json:"todayRevenue"`
	WeekRevenue      int64            `json:"weekRevenue"`
	OrdersByStatus   map[Status]int64 `json:"ordersByStatus"`
	RevenueLast7Days []RevenueDay     `json:"revenueLast7Days"`
	BestSellers      []BestSeller     `json:"bestSellers"`
	LowStockCount    int64            `json:"lowStockCount"`
	CustomersCount   int64            `json:"customersCount"`
}
