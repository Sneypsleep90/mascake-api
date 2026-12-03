package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
)

func writeUseCaseError(w http.ResponseWriter, logger *slog.Logger, err error) {
	var validation *shop.ValidationError
	switch {
	case errors.As(err, &validation):
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Code: "VALIDATION_ERROR", Message: validation.Error(), FieldErrors: validation.Fields,
		})
	case errors.Is(err, domain.ErrInvalidInput):
		writeCodeError(w, http.StatusBadRequest, "INVALID_INPUT", "invalid input")
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, shop.ErrOutOfStock):
		writeCodeError(w, http.StatusConflict, "OUT_OF_STOCK", shop.ErrOutOfStock.Error())
	case errors.Is(err, shop.ErrIdempotencyConflict):
		writeCodeError(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", shop.ErrIdempotencyConflict.Error())
	case errors.Is(err, shop.ErrQuoteRequired):
		writeCodeError(w, http.StatusBadRequest, "QUOTE_REQUIRED", shop.ErrQuoteRequired.Error())
	case errors.Is(err, shop.ErrQuoteNotFound):
		writeCodeError(w, http.StatusNotFound, "QUOTE_NOT_FOUND", shop.ErrQuoteNotFound.Error())
	case errors.Is(err, shop.ErrQuoteMismatch):
		writeCodeError(w, http.StatusConflict, "QUOTE_MISMATCH", shop.ErrQuoteMismatch.Error())
	case errors.Is(err, shop.ErrQuoteExpired):
		writeCodeError(w, http.StatusConflict, "QUOTE_EXPIRED", shop.ErrQuoteExpired.Error())
	case errors.Is(err, shop.ErrQuoteChanged):
		writeCodeError(w, http.StatusConflict, "QUOTE_CHANGED", shop.ErrQuoteChanged.Error())
	case errors.Is(err, domain.ErrUserNotFound), errors.Is(err, domain.ErrCakeNotFound), errors.Is(err, domain.ErrOrderNotFound):
		writeError(w, http.StatusNotFound, "resource not found")
	case errors.Is(err, domain.ErrCakeInactive), errors.Is(err, domain.ErrCannotOrderOwnCake),
		errors.Is(err, domain.ErrInvalidOrderStatus),
		errors.Is(err, domain.ErrInvalidOrderTransition), errors.Is(err, domain.ErrOrderConflict):
		writeCodeError(w, http.StatusConflict, "INVALID_STATUS_TRANSITION", "request conflicts with the current resource state")
	default:
		logger.Error("request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}
