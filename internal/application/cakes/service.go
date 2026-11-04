package cakes

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/google/uuid"
)

type Service struct {
	cakes outbound.CakeRepository
	users outbound.UserRepository
	now   func() time.Time
}

func NewService(cakes outbound.CakeRepository, users outbound.UserRepository) *Service {
	return &Service{cakes: cakes, users: users, now: time.Now}
}

func (s *Service) ListActiveCakes(ctx context.Context, query string) ([]domain.Cake, error) {
	cakes, err := s.cakes.ListActive(ctx, strings.TrimSpace(query))
	if err != nil {
		return nil, fmt.Errorf("listing catalog cakes: %w", err)
	}
	return cakes, nil
}

func (s *Service) GetCake(ctx context.Context, cakeID uuid.UUID) (domain.Cake, error) {
	cake, err := s.cakes.GetActiveByID(ctx, cakeID)
	if err != nil {
		return domain.Cake{}, fmt.Errorf("getting catalog cake: %w", err)
	}
	return cake, nil
}

func (s *Service) CreateCake(
	ctx context.Context,
	sellerID uuid.UUID,
	command inbound.CreateCakeCommand,
) (domain.Cake, error) {
	if err := s.requireSeller(ctx, sellerID); err != nil {
		return domain.Cake{}, err
	}

	cake := domain.Cake{
		ID:           uuid.New(),
		SellerID:     sellerID,
		Title:        strings.TrimSpace(command.Title),
		Description:  strings.TrimSpace(command.Description),
		Category:     strings.TrimSpace(command.Category),
		Price:        command.Price,
		CurrencyCode: strings.ToUpper(strings.TrimSpace(command.CurrencyCode)),
		ImageURL:     strings.TrimSpace(command.ImageURL),
		Active:       true,
		CreatedAt:    s.now().UTC(),
	}
	if err := cake.Validate(); err != nil {
		return domain.Cake{}, err
	}

	created, err := s.cakes.Create(ctx, cake)
	if err != nil {
		return domain.Cake{}, fmt.Errorf("creating cake: %w", err)
	}
	return created, nil
}

func (s *Service) ListSellerCakes(ctx context.Context, sellerID uuid.UUID) ([]domain.Cake, error) {
	if err := s.requireSeller(ctx, sellerID); err != nil {
		return nil, err
	}
	cakes, err := s.cakes.ListBySellerID(ctx, sellerID)
	if err != nil {
		return nil, fmt.Errorf("listing seller cakes: %w", err)
	}
	return cakes, nil
}

func (s *Service) requireSeller(ctx context.Context, sellerID uuid.UUID) error {
	user, err := s.users.GetByID(ctx, sellerID)
	if err != nil {
		return fmt.Errorf("loading seller: %w", err)
	}
	if user.Role != domain.RoleSeller {
		return domain.ErrForbidden
	}
	return nil
}

var _ inbound.CakeUseCase = (*Service)(nil)
