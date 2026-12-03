package shop_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
)

func TestCheckoutDateTimeMoscow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 3, 6, 0, 0, 0, time.UTC)
	settings := shop.Settings{OpenTime: "09:00", CloseTime: "21:00"}
	for _, tt := range []struct {
		name, input, want, code string
	}{
		{name: "opening included", input: "2026-12-04T09:00:00+03:00", want: "2026-12-04T09:00:00+03:00"},
		{name: "just before closing", input: "2026-12-04T20:59:59.999999999+03:00", want: "2026-12-04T20:59:59.999999999+03:00"},
		{name: "UTC converted to Moscow", input: "2026-12-04T06:00:00Z", want: "2026-12-04T09:00:00+03:00"},
		{name: "offset converted to Moscow", input: "2026-12-04T03:00:00-03:00", want: "2026-12-04T09:00:00+03:00"},
		{name: "fractional second after now", input: "2026-12-03T09:00:00.000000001+03:00", want: "2026-12-03T09:00:00.000000001+03:00"},
		{name: "leap day", input: "2028-02-29T12:00:00+03:00", want: "2028-02-29T12:00:00+03:00"},
		{name: "exactly now", input: "2026-12-03T09:00:00+03:00", code: "DATETIME_NOT_FUTURE"},
		{name: "past", input: "2026-12-02T12:00:00+03:00", code: "DATETIME_NOT_FUTURE"},
		{name: "closing excluded", input: "2026-12-04T21:00:00+03:00", code: "OUTSIDE_BUSINESS_HOURS"},
		{name: "before opening", input: "2026-12-04T08:59:59+03:00", code: "OUTSIDE_BUSINESS_HOURS"},
		{name: "UTC outside Moscow hours", input: "2026-12-04T20:00:00Z", code: "OUTSIDE_BUSINESS_HOURS"},
		{name: "free text", input: "вчера в полночь", code: "INVALID_DATETIME"},
		{name: "invalid calendar date", input: "2027-02-29T12:00:00+03:00", code: "INVALID_DATETIME"},
		{name: "timezone missing", input: "2026-12-04T12:00:00", code: "INVALID_DATETIME"},
		{name: "single digit hour", input: "2026-12-04T9:00:00+03:00", code: "INVALID_DATETIME"},
		{name: "invalid offset hour", input: "2026-12-04T12:00:00+24:00", code: "INVALID_DATETIME"},
		{name: "invalid offset minute", input: "2026-12-04T12:00:00+03:60", code: "INVALID_DATETIME"},
		{name: "comma fractional separator", input: "2026-12-04T12:00:00,5+03:00", code: "INVALID_DATETIME"},
		{name: "too many fractional digits", input: "2026-12-04T12:00:00.1234567890+03:00", code: "INVALID_DATETIME"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := (shop.Checkout{DateTime: tt.input}).ValidateDateTime(now, settings)
			if tt.code == "" {
				if err != nil || got != tt.want {
					t.Fatalf("ValidateDateTime() = %q, %v; want %q", got, err, tt.want)
				}
				return
			}
			var validation *shop.ValidationError
			if !errors.As(err, &validation) || len(validation.Fields) != 1 || validation.Fields[0].Code != tt.code {
				t.Fatalf("ValidateDateTime() = %q, %+v; want field code %s", got, err, tt.code)
			}
		})
	}
}
