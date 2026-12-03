package shop_test

import (
	"errors"
	"testing"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/google/uuid"
)

func TestBuildOrderPricingContract(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name                                      string
		price, threshold                          int64
		weight                                    float64
		quantity                                  int
		perPiece, promoEnabled, onPromo, delivery bool
		unit, subtotal, discount, fee, total      int64
	}{
		{name: "documented checkout", price: 3300, weight: 1.5, quantity: 1, threshold: 7000, promoEnabled: true, onPromo: true, delivery: true, unit: 4950, subtotal: 4950, discount: 743, fee: 300, total: 4507},
		{name: "half ruble rounds up", price: 101, weight: 1.5, quantity: 2, threshold: 7000, promoEnabled: true, onPromo: true, unit: 152, subtotal: 304, discount: 46, total: 258},
		{name: "per piece ignores weight", price: 101, weight: 2, quantity: 3, perPiece: true, threshold: 7000, unit: 101, subtotal: 303, total: 303},
		{name: "free delivery before discount", price: 3500, weight: 2, quantity: 1, threshold: 7000, promoEnabled: true, onPromo: true, delivery: true, unit: 7000, subtotal: 7000, discount: 1050, total: 5950},
		{name: "global promo disabled", price: 3300, weight: 1, quantity: 1, threshold: 7000, onPromo: true, delivery: true, unit: 3300, subtotal: 3300, fee: 300, total: 3600},
		{name: "cake outside promo", price: 3300, weight: 1, quantity: 1, threshold: 7000, promoEnabled: true, delivery: true, unit: 3300, subtotal: 3300, fee: 300, total: 3600},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()
			input := shop.Checkout{CustomerName: "Anna", Phone: "+7 999 123-45-67", IsDelivery: tt.delivery, Address: "Moscow", DateTime: "tomorrow", Items: []shop.CartItem{{CakeID: id, WeightKg: tt.weight, Quantity: tt.quantity}}}
			cake := shop.Cake{ID: id, NameEn: "Honey", NameRu: "Медовик", PricePerKg: tt.price, Available: true, Stock: 10, IsPerPiece: tt.perPiece, OnPromo: tt.onPromo}
			settings := shop.Settings{PromoEnabled: tt.promoEnabled, DiscountPercent: 15, DeliveryFee: 300, FreeDeliveryFrom: tt.threshold}
			order, err := shop.BuildOrder(input, []shop.Cake{cake}, settings)
			if err != nil {
				t.Fatal(err)
			}
			if order.Items[0].UnitPrice != tt.unit || order.Subtotal != tt.subtotal || order.Discount != tt.discount || order.DeliveryFee != tt.fee || order.Total != tt.total {
				t.Fatalf("calculated order = %+v, want unit/subtotal/discount/fee/total = %d/%d/%d/%d/%d", order, tt.unit, tt.subtotal, tt.discount, tt.fee, tt.total)
			}
			if tt.perPiece && order.Items[0].WeightKg != 1 {
				t.Fatal("per-piece weight must be normalized")
			}
		})
	}
}

func TestBuildOrderMixedPromotions(t *testing.T) {
	t.Parallel()
	promoID, regularID := uuid.New(), uuid.New()
	input := shop.Checkout{CustomerName: "Anna", Phone: "+7 999 123-45-67", DateTime: "tomorrow", Items: []shop.CartItem{
		{CakeID: promoID, WeightKg: 1, Quantity: 2}, {CakeID: regularID, WeightKg: 1, Quantity: 1},
	}}
	cakes := []shop.Cake{
		{ID: promoID, NameEn: "Promo", NameRu: "Акция", PricePerKg: 1000, Available: true, Stock: 2, OnPromo: true},
		{ID: regularID, NameEn: "Regular", NameRu: "Обычный", PricePerKg: 1000, Available: true, Stock: 1},
	}
	order, err := shop.BuildOrder(input, cakes, shop.Settings{PromoEnabled: true, DiscountPercent: 15})
	if err != nil {
		t.Fatal(err)
	}
	if order.Subtotal != 3000 || order.Discount != 300 || order.Total != 2700 {
		t.Fatalf("discount must only cover promo lines: %+v", order)
	}
}

func TestCheckoutValidationContract(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		change func(*shop.Checkout)
		want   error
	}{
		{name: "missing name", change: func(c *shop.Checkout) { c.CustomerName = " " }, want: domain.ErrInvalidInput},
		{name: "invalid phone", change: func(c *shop.Checkout) { c.Phone = "123" }, want: domain.ErrInvalidInput},
		{name: "missing delivery address", change: func(c *shop.Checkout) { c.IsDelivery = true; c.Address = " " }, want: domain.ErrInvalidInput},
		{name: "no items", change: func(c *shop.Checkout) { c.Items = nil }, want: domain.ErrInvalidInput},
		{name: "unsupported weight", change: func(c *shop.Checkout) { c.Items[0].WeightKg = 1.2 }, want: domain.ErrInvalidInput},
		{name: "zero quantity", change: func(c *shop.Checkout) { c.Items[0].Quantity = 0 }, want: domain.ErrInvalidInput},
		{name: "too many pieces", change: func(c *shop.Checkout) { c.Items[0].Quantity = 101 }, want: domain.ErrInvalidInput},
		{name: "zero cake UUID", change: func(c *shop.Checkout) { c.Items[0].CakeID = uuid.Nil }, want: domain.ErrInvalidInput},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := shop.Checkout{CustomerName: "Anna", Phone: "+7 999 123-45-67", DateTime: "tomorrow", Items: []shop.CartItem{{CakeID: uuid.New(), WeightKg: 1, Quantity: 1}}}
			tt.change(&input)
			if err := input.Validate(); !errors.Is(err, tt.want) {
				t.Fatalf("Validate() = %v, want %v", err, tt.want)
			}
		})
	}
}
