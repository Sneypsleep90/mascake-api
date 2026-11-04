package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
)

func writeUseCaseError(w http.ResponseWriter, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid input")
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, domain.ErrUserNotFound), errors.Is(err, domain.ErrCakeNotFound), errors.Is(err, domain.ErrOrderNotFound):
		writeError(w, http.StatusNotFound, "resource not found")
	case errors.Is(err, domain.ErrCakeInactive), errors.Is(err, domain.ErrCannotOrderOwnCake),
		errors.Is(err, domain.ErrInvalidOrderStatus),
		errors.Is(err, domain.ErrInvalidOrderTransition), errors.Is(err, domain.ErrOrderConflict):
		writeError(w, http.StatusConflict, "request conflicts with the current resource state")
	default:
		logger.Error("request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}
