package inbound

import (
	"context"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/google/uuid"
)

type RegisterCommand struct {
	Name     string
	Email    string
	Password string
	Role     domain.Role
}

type LoginCommand struct {
	Email    string
	Password string
}

type AuthResult struct {
	AccessToken string
	User        domain.User
}

type AuthUseCase interface {
	Register(ctx context.Context, command RegisterCommand) (AuthResult, error)
	Login(ctx context.Context, command LoginCommand) (AuthResult, error)
}

type CakeUseCase interface {
	CreateCake(ctx context.Context, cake domain.Cake) (domain.Cake, error)
	GetCake(ctx context.Context, cakeID uuid.UUID) (domain.Cake, error)
	ListSellerCakes(ctx context.Context, sellerID uuid.UUID) ([]domain.Cake, error)
}

type OrderUseCase interface {
	PlaceOrder(ctx context.Context, cakeID, customerID uuid.UUID) (domain.Order, error)
	GetOrder(ctx context.Context, orderID uuid.UUID) (domain.Order, error)
	ChangeOrderStatus(ctx context.Context, orderID uuid.UUID, status domain.OrderStatus) (domain.Order, error)
}
