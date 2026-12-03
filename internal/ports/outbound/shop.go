package outbound

import (
	"context"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/google/uuid"
)

type ShopRepository interface {
	ListCakes(ctx context.Context, filter shop.CakeFilter) ([]shop.Cake, error)
	GetCake(ctx context.Context, id uuid.UUID) (shop.Cake, error)
	CreateCake(ctx context.Context, actorID, key uuid.UUID, cake shop.Cake) (shop.Cake, error)
	UpdateCake(ctx context.Context, cake shop.Cake) (shop.Cake, error)
	PatchCake(ctx context.Context, id uuid.UUID, patch shop.CakePatch) (shop.Cake, error)
	DeleteCake(ctx context.Context, id uuid.UUID) error
	GetSettings(ctx context.Context) (shop.Settings, error)
	UpdateSettings(ctx context.Context, settings shop.Settings) (shop.Settings, error)
	Quote(ctx context.Context, customerID uuid.UUID, input shop.Checkout) (shop.Quote, error)
	Checkout(ctx context.Context, customerID, key uuid.UUID, input shop.Checkout) (shop.Order, error)
	ListOrders(ctx context.Context, customerID uuid.UUID, filter shop.OrderFilter) ([]shop.Order, error)
	GetOrder(ctx context.Context, id int64, customerID uuid.UUID) (shop.Order, error)
	ChangeStatus(ctx context.Context, id int64, status shop.Status) (shop.Order, error)
	ListCustomers(ctx context.Context, limit, offset int) ([]shop.Customer, error)
	Analytics(ctx context.Context, now time.Time) (shop.Analytics, error)
}
