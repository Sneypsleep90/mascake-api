package domain

import (
	"math"
	"net/url"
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
	SellerName   string
	Active       bool
	CreatedAt    time.Time
}

func (c Cake) Validate() error {
	if c.ID == uuid.Nil || c.SellerID == uuid.Nil || strings.TrimSpace(c.Title) == "" ||
		strings.TrimSpace(c.Description) == "" || strings.TrimSpace(c.Category) == "" ||
		strings.TrimSpace(c.ImageURL) == "" || c.Price <= 0 ||
		c.Price > 9999999999.99 || math.IsNaN(c.Price) || math.IsInf(c.Price, 0) ||
		c.CurrencyCode == "" {
		return ErrInvalidInput
	}
	if len(c.CurrencyCode) != 3 {
		return ErrInvalidInput
	}
	for _, character := range c.CurrencyCode {
		if character < 'A' || character > 'Z' {
			return ErrInvalidInput
		}
	}
	imageURL, err := url.ParseRequestURI(strings.TrimSpace(c.ImageURL))
	if err != nil || imageURL.Host == "" || (imageURL.Scheme != "http" && imageURL.Scheme != "https") {
		return ErrInvalidInput
	}
	return nil
}
