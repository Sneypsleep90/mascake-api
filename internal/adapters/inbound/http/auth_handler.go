package http

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/google/uuid"
)

type AuthHandler struct {
	useCase inbound.AuthUseCase
	logger  *slog.Logger
}

type registerRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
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
	Phone     string    `json:"phone"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

func NewAuthHandler(useCase inbound.AuthUseCase, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{useCase: useCase, logger: logger}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var request registerRequest
	if err := decodeJSON(w, r, &request, "name", "email", "password"); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := h.useCase.Register(r.Context(), inbound.RegisterCommand{
		Name:     request.Name,
		Email:    request.Email,
		Phone:    request.Phone,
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
	if err := decodeJSON(w, r, &request, "email", "password"); err != nil {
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
		writeCodeError(w, http.StatusConflict, "EMAIL_ALREADY_EXISTS", "email already registered")
	case errors.Is(err, domain.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "user not found")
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
		User:        toUserOutput(result.User),
	}
}

func toUserOutput(user domain.User) userOutput {
	return userOutput{
		ID: user.ID, Name: user.Name, Email: user.Email, Phone: user.Phone,
		Role: string(user.Role), CreatedAt: user.CreatedAt,
	}
}

func (h *AuthHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	user, err := h.useCase.GetProfile(r.Context(), principal.UserID)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserOutput(user))
}

func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var command inbound.ProfileCommand
	if err := decodeJSON(w, r, &command); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	user, err := h.useCase.UpdateProfile(r.Context(), principal.UserID, command)
	if err != nil {
		h.writeAuthError(w, err, false)
		return
	}
	writeJSON(w, http.StatusOK, toUserOutput(user))
}
