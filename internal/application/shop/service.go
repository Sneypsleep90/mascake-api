package shop

import (
	"context"
	"strings"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/google/uuid"
)

type Service struct {
	repository outbound.ShopRepository
}

func NewService(repository outbound.ShopRepository) *Service {
	return &Service{repository: repository}
}

func (s *Service) ListCakes(ctx context.Context, f shop.CakeFilter) ([]shop.Cake, error) {
	validCategory := f.Category == "" || shop.ValidCategory(f.Category)
	validTag := f.Tag == "" || shop.ValidTag(f.Tag)
	validSort := f.Sort == "" || f.Sort == "price_asc" || f.Sort == "price_desc"
	if !validCategory || !validTag || !validSort || len(f.Query) > 500 {
		return nil, domain.ErrInvalidInput
	}
	f.Query = strings.TrimSpace(f.Query)
	return s.repository.ListCakes(ctx, f)
}

func (s *Service) GetCake(ctx context.Context, id uuid.UUID) (shop.Cake, error) {
	return s.repository.GetCake(ctx, id)
}

func (s *Service) CreateCake(ctx context.Context, actorID, key uuid.UUID, cake shop.Cake) (shop.Cake, error) {
	if actorID == uuid.Nil || key == uuid.Nil {
		return shop.Cake{}, domain.ErrInvalidInput
	}
	// Resolve the key before validating changed values, normalizing names or
	// assigning an ID. A changed body must consistently conflict with a used key.
	return s.repository.CreateCake(ctx, actorID, key, cake)
}

func (s *Service) UpdateCake(ctx context.Context, cake shop.Cake) (shop.Cake, error) {
	cake.NameEn = strings.TrimSpace(cake.NameEn)
	cake.NameRu = strings.TrimSpace(cake.NameRu)
	if cake.Tags == nil {
		cake.Tags = []string{}
	}
	if err := cake.Validate(); err != nil {
		return shop.Cake{}, err
	}
	return s.repository.UpdateCake(ctx, cake)
}

func (s *Service) DeleteCake(ctx context.Context, id uuid.UUID) error {
	return s.repository.DeleteCake(ctx, id)
}

func (s *Service) PatchCake(ctx context.Context, id uuid.UUID, patch shop.CakePatch) (shop.Cake, error) {
	if patch.Available == nil && patch.OnPromo == nil && patch.Stock == nil {
		return shop.Cake{}, domain.ErrInvalidInput
	}
	if patch.Stock != nil && (*patch.Stock < 0 || *patch.Stock > 1000000) {
		return shop.Cake{}, domain.ErrInvalidInput
	}
	return s.repository.PatchCake(ctx, id, patch)
}

func (s *Service) GetSettings(ctx context.Context) (shop.Settings, error) {
	return s.repository.GetSettings(ctx)
}

func (s *Service) UpdateSettings(ctx context.Context, settings shop.Settings) (shop.Settings, error) {
	if err := settings.Validate(); err != nil {
		return shop.Settings{}, err
	}
	return s.repository.UpdateSettings(ctx, settings)
}

func (s *Service) Checkout(ctx context.Context, customerID, key uuid.UUID, input shop.Checkout) (shop.Order, error) {
	if key == uuid.Nil || customerID == uuid.Nil {
		return shop.Order{}, domain.ErrInvalidInput
	}
	// The repository resolves successful retries before quote/time validation.
	return s.repository.Checkout(ctx, customerID, key, input)
}

func (s *Service) Quote(ctx context.Context, customerID uuid.UUID, input shop.Checkout) (shop.Quote, error) {
	if customerID == uuid.Nil || input.QuoteID != nil {
		return shop.Quote{}, domain.ErrInvalidInput
	}
	if err := input.Validate(); err != nil {
		return shop.Quote{}, err
	}
	return s.repository.Quote(ctx, customerID, input)
}

func (s *Service) ListOrders(ctx context.Context, customerID uuid.UUID, filter shop.OrderFilter) ([]shop.Order, error) {
	if filter.Status != "" && !filter.Status.Valid() {
		return nil, domain.ErrInvalidInput
	}
	if filter.From < 0 || filter.To < 0 || (filter.To != 0 && filter.To <= filter.From) {
		return nil, domain.ErrInvalidInput
	}
	return s.repository.ListOrders(ctx, customerID, filter)
}

func (s *Service) GetOrder(ctx context.Context, id int64, customerID uuid.UUID) (shop.Order, error) {
	return s.repository.GetOrder(ctx, id, customerID)
}

func (s *Service) ChangeStatus(ctx context.Context, id int64, status shop.Status) (shop.Order, error) {
	if !status.Valid() {
		return shop.Order{}, domain.ErrInvalidInput
	}
	return s.repository.ChangeStatus(ctx, id, status)
}

func (s *Service) ListCustomers(ctx context.Context, limit, offset int) ([]shop.Customer, error) {
	return s.repository.ListCustomers(ctx, limit, offset)
}

func (s *Service) Analytics(ctx context.Context) (shop.Analytics, error) {
	return s.repository.Analytics(ctx, time.Now())
}

var _ inbound.ShopUseCase = (*Service)(nil)
