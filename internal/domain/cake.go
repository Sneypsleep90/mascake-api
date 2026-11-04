package domain

import (
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Cake struct {
	ID           uuid.UUID
	SellerID     uuid.UUID
	Title        string
	Description  string
	Category     string
	Price        float64
	CurrencyCode string
	ImageURL     string
	CreatedAt    time.Time
}

func (c Cake) Validate() error {
	if c.ID == uuid.Nil || c.SellerID == uuid.Nil || strings.TrimSpace(c.Title) == "" ||
		strings.TrimSpace(c.Category) == "" || c.Price <= 0 || math.IsNaN(c.Price) || math.IsInf(c.Price, 0) ||
		c.CurrencyCode == "" {
		return ErrInvalidInput
	}
	if len(c.CurrencyCode) != 3 {
		return ErrInvalidInput
	}
	return nil
}
