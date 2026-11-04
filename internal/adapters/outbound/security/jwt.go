package security

import (
	"errors"
	"fmt"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const minimumJWTSecretLength = 32

var ErrInvalidToken = errors.New("invalid token")

type JWTTokenService struct {
	secret []byte
	ttl    time.Duration
}

type jwtClaims struct {
	UserID string      `json:"userID"`
	Role   domain.Role `json:"role"`
	jwt.RegisteredClaims
}

func NewJWTTokenService(secret string, ttl time.Duration) (*JWTTokenService, error) {
	if len(secret) < minimumJWTSecretLength {
		return nil, fmt.Errorf("JWT secret must contain at least %d bytes", minimumJWTSecretLength)
	}
	if ttl <= 0 {
		return nil, errors.New("JWT expiration must be positive")
	}
	return &JWTTokenService{secret: []byte(secret), ttl: ttl}, nil
}

func (s *JWTTokenService) Generate(userID uuid.UUID, role domain.Role) (string, error) {
	if userID == uuid.Nil || !role.Valid() {
		return "", domain.ErrInvalidInput
	}

	now := time.Now()
	claims := jwtClaims{
		UserID: userID.String(),
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}

func (s *JWTTokenService) Verify(tokenString string) (outbound.TokenClaims, error) {
	claims := &jwtClaims{}
	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, ErrInvalidToken
			}
			return s.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil || token == nil || !token.Valid {
		return outbound.TokenClaims{}, ErrInvalidToken
	}

	userID, err := uuid.Parse(claims.UserID)
	if err != nil || userID == uuid.Nil || !claims.Role.Valid() || claims.Subject != claims.UserID {
		return outbound.TokenClaims{}, ErrInvalidToken
	}
	return outbound.TokenClaims{UserID: userID, Role: claims.Role}, nil
}
