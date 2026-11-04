package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleCustomer Role = "CUSTOMER"
	RoleSeller   Role = "SELLER"
)

func (r Role) Valid() bool {
	return r == RoleCustomer || r == RoleSeller
}

type User struct {
	ID           uuid.UUID
	Name         string
	Email        string
	PasswordHash string
	Role         Role
	CreatedAt    time.Time
}

func (u User) Validate() error {
	if u.ID == uuid.Nil || strings.TrimSpace(u.Name) == "" || u.Email == "" || u.PasswordHash == "" {
		return ErrInvalidInput
	}
	if !u.Role.Valid() {
		return ErrInvalidRole
	}
	return nil
}
