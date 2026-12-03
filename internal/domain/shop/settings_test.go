package shop_test

import (
	"testing"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
)

func TestSettingsHoursContract(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, open, close string
		valid             bool
	}{
		{name: "canonical hours", open: "09:00", close: "21:00", valid: true},
		{name: "single digit hour", open: "9:00", close: "21:00"},
		{name: "overnight", open: "21:00", close: "09:00"},
		{name: "equal", open: "09:00", close: "09:00"},
		{name: "invalid minutes", open: "09:60", close: "21:00"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			settings := shop.Settings{OpenTime: tt.open, CloseTime: tt.close, ContactPhone: "+7 999 123-45-67"}
			if err := settings.Validate(); (err == nil) != tt.valid {
				t.Fatalf("Validate() = %v, valid = %v", err, tt.valid)
			}
		})
	}
}
