package shop

import (
	"fmt"
	"regexp"
	"time"
	_ "time/tzdata" // Keep the business timezone available in minimal runtime images.

	"github.com/Sneypsleep90/mascake-api/internal/domain"
)

const BusinessTimeZone = "Europe/Moscow"

var (
	rfc3339DateTime = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)
	moscowLocation  = loadBusinessLocation()
)

func loadBusinessLocation() *time.Location {
	location, err := time.LoadLocation(BusinessTimeZone)
	if err != nil {
		panic(err) // Embedded tzdata guarantees this location on supported builds.
	}
	return location
}

type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string { return "invalid order dateTime" }

func (e *ValidationError) Unwrap() error { return domain.ErrInvalidInput }

func dateTimeError(code, message string) error {
	return &ValidationError{Fields: []FieldError{{Field: "dateTime", Code: code, Message: message}}}
}

// ValidateDateTime applies only to new quotes/orders, never to historical reads
// or successful idempotent retries. Business hours are [openTime, closeTime).
func (c Checkout) ValidateDateTime(now time.Time, settings Settings) (string, error) {
	date, err := time.Parse(time.RFC3339Nano, c.DateTime)
	if err != nil || !rfc3339DateTime.MatchString(c.DateTime) {
		return "", dateTimeError("INVALID_DATETIME", "Укажите корректную дату RFC3339 с часовым смещением, например 2026-12-04T12:00:00+03:00")
	}
	if !date.After(now) {
		return "", dateTimeError("DATETIME_NOT_FUTURE", "Дата и время получения должны быть в будущем")
	}
	open, openErr := time.Parse("15:04", settings.OpenTime)
	closeTime, closeErr := time.Parse("15:04", settings.CloseTime)
	if openErr != nil || closeErr != nil || !open.Before(closeTime) {
		return "", fmt.Errorf("invalid stored business hours")
	}
	local := date.In(moscowLocation)
	minute := local.Hour()*60 + local.Minute()
	outsideHours := minute < open.Hour()*60+open.Minute() || minute >= closeTime.Hour()*60+closeTime.Minute()
	if outsideHours {
		message := fmt.Sprintf("Время получения должно быть с %s включительно до %s исключительно (%s)",
			settings.OpenTime, settings.CloseTime, BusinessTimeZone)
		return "", dateTimeError("OUTSIDE_BUSINESS_HOURS", message)
	}
	return local.Format(time.RFC3339Nano), nil
}
