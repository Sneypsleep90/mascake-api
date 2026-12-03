package inbound

import (
	"context"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/google/uuid"
)

type RegisterCommand struct {
	Name     string
	Email    string
	Phone    string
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
	GetProfile(ctx context.Context, id uuid.UUID) (domain.User, error)
	UpdateProfile(ctx context.Context, id uuid.UUID, command ProfileCommand) (domain.User, error)
}

type ProfileCommand struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
	Phone *string `json:"phone"`
}

type CreateCakeCommand struct {
	Title        string
	Description  string
	Category     string
	Price        float64
	CurrencyCode string
	ImageURL     string
}

type CakeUseCase interface {
	ListActiveCakes(ctx context.Context, query string) ([]domain.Cake, error)
	GetCake(ctx context.Context, cakeID uuid.UUID) (domain.Cake, error)
	CreateCake(ctx context.Context, sellerID uuid.UUID, command CreateCakeCommand) (domain.Cake, error)
	ListSellerCakes(ctx context.Context, sellerID uuid.UUID) ([]domain.Cake, error)
}

type OrderUseCase interface {
	PlaceOrder(ctx context.Context, cakeID, customerID uuid.UUID) (domain.Order, error)
	ListCustomerOrders(ctx context.Context, customerID uuid.UUID) ([]domain.Order, error)
	ListSellerOrders(ctx context.Context, sellerID uuid.UUID) ([]domain.Order, error)
	ChangeOrderStatus(ctx context.Context, orderID, sellerID uuid.UUID, status domain.OrderStatus) (domain.Order, error)
}
