package orders

import (
	"context"
	"fmt"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/google/uuid"
)

type Service struct {
	orders outbound.OrderRepository
	cakes  outbound.CakeRepository
	users  outbound.UserRepository
	now    func() time.Time
}

func NewService(
	orders outbound.OrderRepository,
	cakes outbound.CakeRepository,
	users outbound.UserRepository,
) *Service {
	return &Service{orders: orders, cakes: cakes, users: users, now: time.Now}
}

func (s *Service) PlaceOrder(ctx context.Context, cakeID, customerID uuid.UUID) (domain.Order, error) {
	if err := s.requireRole(ctx, customerID, domain.RoleCustomer); err != nil {
		return domain.Order{}, err
	}

	cake, err := s.cakes.GetByID(ctx, cakeID)
	if err != nil {
		return domain.Order{}, fmt.Errorf("loading cake for order: %w", err)
	}
	if !cake.Active {
		return domain.Order{}, domain.ErrCakeInactive
	}

	order := domain.Order{
		ID:         uuid.New(),
		CakeID:     cake.ID,
		CustomerID: customerID,
		SellerID:   cake.SellerID,
		Price:      cake.Price,
		Status:     domain.OrderStatusNew,
		CreatedAt:  s.now().UTC(),
	}
	if err := order.Validate(); err != nil {
		return domain.Order{}, err
	}

	created, err := s.orders.CreateForActiveCake(ctx, order)
	if err != nil {
		return domain.Order{}, fmt.Errorf("creating order: %w", err)
	}
	return created, nil
}

func (s *Service) ListCustomerOrders(ctx context.Context, customerID uuid.UUID) ([]domain.Order, error) {
	if err := s.requireRole(ctx, customerID, domain.RoleCustomer); err != nil {
		return nil, err
	}
	orders, err := s.orders.ListByCustomerID(ctx, customerID)
	if err != nil {
		return nil, fmt.Errorf("listing customer orders: %w", err)
	}
	return orders, nil
}

func (s *Service) ListSellerOrders(ctx context.Context, sellerID uuid.UUID) ([]domain.Order, error) {
	if err := s.requireRole(ctx, sellerID, domain.RoleSeller); err != nil {
		return nil, err
	}
	orders, err := s.orders.ListBySellerID(ctx, sellerID)
	if err != nil {
		return nil, fmt.Errorf("listing seller orders: %w", err)
	}
	return orders, nil
}

func (s *Service) ChangeOrderStatus(
	ctx context.Context,
	orderID uuid.UUID,
	sellerID uuid.UUID,
	status domain.OrderStatus,
) (domain.Order, error) {
	if err := s.requireRole(ctx, sellerID, domain.RoleSeller); err != nil {
		return domain.Order{}, err
	}

	order, err := s.orders.GetByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, fmt.Errorf("loading order for status update: %w", err)
	}
	if order.SellerID != sellerID {
		return domain.Order{}, domain.ErrOrderNotFound
	}

	transitioned, err := order.TransitionTo(status)
	if err != nil {
		return domain.Order{}, err
	}
	updated, err := s.orders.UpdateStatusForSeller(
		ctx,
		orderID,
		sellerID,
		order.Status,
		transitioned.Status,
	)
	if err != nil {
		return domain.Order{}, fmt.Errorf("updating order status: %w", err)
	}
	return updated, nil
}

func (s *Service) requireRole(ctx context.Context, userID uuid.UUID, role domain.Role) error {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("loading order actor: %w", err)
	}
	if user.Role != role {
		return domain.ErrForbidden
	}
	return nil
}

var _ inbound.OrderUseCase = (*Service)(nil)
