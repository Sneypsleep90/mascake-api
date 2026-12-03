package outbound

import (
	"context"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/google/uuid"
)

type UserRepository interface {
	Create(ctx context.Context, user domain.User) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	UpdateProfile(ctx context.Context, user domain.User) (domain.User, error)
}

type CakeRepository interface {
	Create(ctx context.Context, cake domain.Cake) (domain.Cake, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.Cake, error)
	GetActiveByID(ctx context.Context, id uuid.UUID) (domain.Cake, error)
	ListActive(ctx context.Context, query string) ([]domain.Cake, error)
	ListBySellerID(ctx context.Context, sellerID uuid.UUID) ([]domain.Cake, error)
}

type OrderRepository interface {
	CreateForActiveCake(ctx context.Context, order domain.Order) (domain.Order, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.Order, error)
	UpdateStatusForSeller(
		ctx context.Context,
		id uuid.UUID,
		sellerID uuid.UUID,
		expectedStatus domain.OrderStatus,
		status domain.OrderStatus,
	) (domain.Order, error)
	ListByCustomerID(ctx context.Context, customerID uuid.UUID) ([]domain.Order, error)
	ListBySellerID(ctx context.Context, sellerID uuid.UUID) ([]domain.Order, error)
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(passwordHash, password string) error
}

type TokenClaims struct {
	UserID uuid.UUID
	Role   domain.Role
}

type TokenService interface {
	Generate(userID uuid.UUID, role domain.Role) (string, error)
	Verify(token string) (TokenClaims, error)
}
