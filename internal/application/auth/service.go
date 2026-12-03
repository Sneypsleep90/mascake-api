package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/google/uuid"
)

const (
	minimumPasswordCharacters  = 8
	maximumBcryptPasswordBytes = 72
)

type Service struct {
	users  outbound.UserRepository
	hasher outbound.PasswordHasher
	tokens outbound.TokenService
	now    func() time.Time
}

func NewService(
	users outbound.UserRepository,
	hasher outbound.PasswordHasher,
	tokens outbound.TokenService,
) *Service {
	return &Service{
		users:  users,
		hasher: hasher,
		tokens: tokens,
		now:    time.Now,
	}
}

func (s *Service) Register(ctx context.Context, command inbound.RegisterCommand) (inbound.AuthResult, error) {
	if command.Role == "" {
		command.Role = domain.RoleCustomer
	}
	if command.Role != domain.RoleCustomer && command.Role != domain.RoleSeller {
		return inbound.AuthResult{}, domain.ErrInvalidRole
	}

	name := strings.TrimSpace(command.Name)
	phone := strings.TrimSpace(command.Phone)
	if len(name) > 500 || (phone != "" && !shop.ValidPhone(phone)) {
		return inbound.AuthResult{}, domain.ErrInvalidInput
	}
	email, err := normalizeEmail(command.Email)
	if err != nil || name == "" || !validPassword(command.Password) {
		return inbound.AuthResult{}, domain.ErrInvalidInput
	}

	_, err = s.users.GetByEmail(ctx, email)
	switch {
	case err == nil:
		return inbound.AuthResult{}, domain.ErrEmailAlreadyExists
	case errors.Is(err, domain.ErrUserNotFound):
		// Continue with the create; the unique index handles concurrent registrations.
	case err != nil:
		return inbound.AuthResult{}, fmt.Errorf("checking email uniqueness: %w", err)
	}

	passwordHash, err := s.hasher.Hash(command.Password)
	if err != nil {
		return inbound.AuthResult{}, fmt.Errorf("hashing password: %w", err)
	}

	user := domain.User{
		ID:           uuid.New(),
		Name:         name,
		Email:        email,
		Phone:        phone,
		PasswordHash: passwordHash,
		Role:         command.Role,
		CreatedAt:    s.now().UTC(),
	}
	if err := user.Validate(); err != nil {
		return inbound.AuthResult{}, err
	}

	user, err = s.users.Create(ctx, user)
	if err != nil {
		return inbound.AuthResult{}, fmt.Errorf("creating user: %w", err)
	}

	accessToken, err := s.tokens.Generate(user.ID, user.Role)
	if err != nil {
		return inbound.AuthResult{}, fmt.Errorf("generating access token: %w", err)
	}

	return inbound.AuthResult{AccessToken: accessToken, User: user}, nil
}

func (s *Service) Login(ctx context.Context, command inbound.LoginCommand) (inbound.AuthResult, error) {
	email, err := normalizeEmail(command.Email)
	if err != nil || command.Password == "" {
		return inbound.AuthResult{}, domain.ErrInvalidCredentials
	}

	user, err := s.users.GetByEmail(ctx, email)
	if errors.Is(err, domain.ErrUserNotFound) {
		return inbound.AuthResult{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return inbound.AuthResult{}, fmt.Errorf("looking up user: %w", err)
	}

	if err := s.hasher.Compare(user.PasswordHash, command.Password); err != nil {
		return inbound.AuthResult{}, domain.ErrInvalidCredentials
	}
	if !user.Role.Valid() {
		return inbound.AuthResult{}, fmt.Errorf("stored user has invalid role: %w", domain.ErrInvalidRole)
	}

	accessToken, err := s.tokens.Generate(user.ID, user.Role)
	if err != nil {
		return inbound.AuthResult{}, fmt.Errorf("generating access token: %w", err)
	}

	return inbound.AuthResult{AccessToken: accessToken, User: user}, nil
}

func normalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	if email == "" || len(email) > 254 {
		return "", domain.ErrInvalidInput
	}

	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", domain.ErrInvalidInput
	}
	return email, nil
}

func validPassword(password string) bool {
	return utf8.RuneCountInString(password) >= minimumPasswordCharacters &&
		len(password) <= maximumBcryptPasswordBytes
}

func (s *Service) GetProfile(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return s.users.GetByID(ctx, id)
}

func (s *Service) UpdateProfile(ctx context.Context, id uuid.UUID, command inbound.ProfileCommand) (domain.User, error) {
	if command.Name == nil && command.Email == nil && command.Phone == nil {
		return domain.User{}, domain.ErrInvalidInput
	}
	user, err := s.users.GetByID(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	if command.Name != nil {
		user.Name = strings.TrimSpace(*command.Name)
	}
	if user.Name == "" || len(user.Name) > 500 {
		return domain.User{}, domain.ErrInvalidInput
	}
	if command.Phone != nil {
		user.Phone = strings.TrimSpace(*command.Phone)
		if !shop.ValidPhone(user.Phone) {
			return domain.User{}, domain.ErrInvalidInput
		}
	}
	if command.Email != nil {
		user.Email, err = normalizeEmail(*command.Email)
		if err != nil {
			return domain.User{}, err
		}
	}
	return s.users.UpdateProfile(ctx, user)
}
