package http

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type CakeHandler struct {
	useCase inbound.CakeUseCase
	logger  *slog.Logger
}

type createCakeRequest struct {
	Title        string  `json:"title"`
	Description  string  `json:"description"`
	Category     string  `json:"category"`
	Price        float64 `json:"price"`
	CurrencyCode string  `json:"currencyCode"`
	ImageURL     string  `json:"imageUrl"`
}

type cakeResponse struct {
	ID           uuid.UUID `json:"id"`
	SellerID     uuid.UUID `json:"sellerId"`
	SellerName   string    `json:"sellerName"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Category     string    `json:"category"`
	Price        float64   `json:"price"`
	CurrencyCode string    `json:"currencyCode"`
	ImageURL     string    `json:"imageUrl"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"createdAt"`
}

func NewCakeHandler(useCase inbound.CakeUseCase, logger *slog.Logger) *CakeHandler {
	return &CakeHandler{useCase: useCase, logger: logger}
}

func (h *CakeHandler) ListCatalog(w http.ResponseWriter, r *http.Request) {
	cakes, err := h.useCase.ListActiveCakes(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}

	response := make([]cakeResponse, 0, len(cakes))
	for _, cake := range cakes {
		response = append(response, toCakeResponse(cake))
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *CakeHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	cakeID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid cake id")
		return
	}

	cake, err := h.useCase.GetCake(r.Context(), cakeID)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toCakeResponse(cake))
}

func (h *CakeHandler) Create(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var request createCakeRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cake, err := h.useCase.CreateCake(r.Context(), principal.UserID, inbound.CreateCakeCommand{
		Title:        request.Title,
		Description:  request.Description,
		Category:     request.Category,
		Price:        request.Price,
		CurrencyCode: request.CurrencyCode,
		ImageURL:     request.ImageURL,
	})
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCakeResponse(cake))
}

func (h *CakeHandler) ListSellerCakes(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	cakes, err := h.useCase.ListSellerCakes(r.Context(), principal.UserID)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	response := make([]cakeResponse, 0, len(cakes))
	for _, cake := range cakes {
		response = append(response, toCakeResponse(cake))
	}
	writeJSON(w, http.StatusOK, response)
}

func toCakeResponse(cake domain.Cake) cakeResponse {
	return cakeResponse{
		ID:           cake.ID,
		SellerID:     cake.SellerID,
		SellerName:   cake.SellerName,
		Title:        cake.Title,
		Description:  cake.Description,
		Category:     cake.Category,
		Price:        cake.Price,
		CurrencyCode: cake.CurrencyCode,
		ImageURL:     cake.ImageURL,
		Active:       cake.Active,
		CreatedAt:    cake.CreatedAt,
	}
}
