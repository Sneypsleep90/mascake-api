package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/google/uuid"
)

const maxRequestBodyBytes = 1 << 20

type AuthHandler struct {
	useCase inbound.AuthUseCase
	logger  *slog.Logger
}

type registerRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type authResponse struct {
	AccessToken string     `json:"accessToken"`
	User        userOutput `json:"user"`
}

type userOutput struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type errorResponse struct {
	Message string `json:"message"`
}

func NewAuthHandler(useCase inbound.AuthUseCase, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{useCase: useCase, logger: logger}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var request registerRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := h.useCase.Register(r.Context(), inbound.RegisterCommand{
		Name:     request.Name,
		Email:    request.Email,
		Password: request.Password,
		Role:     domain.Role(request.Role),
	})
	if err != nil {
		h.writeAuthError(w, err, false)
		return
	}

	writeJSON(w, http.StatusCreated, toAuthResponse(result))
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := h.useCase.Login(r.Context(), inbound.LoginCommand{
		Email:    request.Email,
		Password: request.Password,
	})
	if err != nil {
		h.writeAuthError(w, err, true)
		return
	}

	writeJSON(w, http.StatusOK, toAuthResponse(result))
}

func (h *AuthHandler) writeAuthError(w http.ResponseWriter, err error, login bool) {
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid email or password")
	case errors.Is(err, domain.ErrEmailAlreadyExists):
		writeError(w, http.StatusConflict, "email already registered")
	case errors.Is(err, domain.ErrInvalidInput), errors.Is(err, domain.ErrInvalidRole):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		h.logger.Error("authentication request failed", "login", login, "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func toAuthResponse(result inbound.AuthResult) authResponse {
	return authResponse{
		AccessToken: result.AccessToken,
		User: userOutput{
			ID:        result.User.ID,
			Name:      result.User.Name,
			Email:     result.User.Email,
			Role:      string(result.User.Role),
			CreatedAt: result.User.CreatedAt,
		},
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("encoding HTTP response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Message: message})
}
