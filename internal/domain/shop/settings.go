package shop

import (
	"strings"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
)

type Settings struct {
	PromoEnabled     bool   `json:"promoEnabled"`
	DiscountPercent  int64  `json:"discountPercent"`
	DeliveryFee      int64  `json:"deliveryFee"`
	FreeDeliveryFrom int64  `json:"freeDeliveryFrom"`
	OpenTime         string `json:"openTime"`
	CloseTime        string `json:"closeTime"`
	ContactPhone     string `json:"contactPhone"`
}

func (s Settings) Validate() error {
	validDiscount := s.DiscountPercent >= 0 && s.DiscountPercent <= 100
	validFees := s.DeliveryFee >= 0 && s.DeliveryFee <= 1000000 && s.FreeDeliveryFrom >= 0 && s.FreeDeliveryFrom <= 1000000000
	if !validDiscount || !validFees || !ValidPhone(s.ContactPhone) {
		return domain.ErrInvalidInput
	}
	open, openErr := time.Parse("15:04", s.OpenTime)
	closeTime, closeErr := time.Parse("15:04", s.CloseTime)
	canonicalHours := len(s.OpenTime) == 5 && len(s.CloseTime) == 5
	if !canonicalHours || openErr != nil || closeErr != nil || !open.Before(closeTime) {
		return domain.ErrInvalidInput
	}
	return nil
}

func ValidPhone(phone string) bool {
	if len(phone) > 50 {
		return false
	}
	digits := 0
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits++
			continue
		}
		if !strings.ContainsRune("+()- .", r) {
			return false
		}
	}
	return digits >= 10 && digits <= 15
}
