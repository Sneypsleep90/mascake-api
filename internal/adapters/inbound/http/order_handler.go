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

type OrderHandler struct {
	useCase inbound.OrderUseCase
	logger  *slog.Logger
}

type createOrderRequest struct {
	CakeID string `json:"cakeId"`
}

type changeOrderStatusRequest struct {
	Status string `json:"status"`
}

type orderResponse struct {
	ID         uuid.UUID `json:"id"`
	CakeID     uuid.UUID `json:"cakeId"`
	CustomerID uuid.UUID `json:"customerId"`
	SellerID   uuid.UUID `json:"sellerId"`
	Price      float64   `json:"price"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
}

func NewOrderHandler(useCase inbound.OrderUseCase, logger *slog.Logger) *OrderHandler {
	return &OrderHandler{useCase: useCase, logger: logger}
}

func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var request createOrderRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cakeID, err := uuid.Parse(request.CakeID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid cake id")
		return
	}

	order, err := h.useCase.PlaceOrder(r.Context(), cakeID, principal.UserID)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, toOrderResponse(order))
}

func (h *OrderHandler) ListMyOrders(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	orders, err := h.useCase.ListCustomerOrders(r.Context(), principal.UserID)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeOrders(w, orders)
}

func (h *OrderHandler) ListSellerOrders(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	orders, err := h.useCase.ListSellerOrders(r.Context(), principal.UserID)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeOrders(w, orders)
}

func (h *OrderHandler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid order id")
		return
	}

	var request changeOrderStatusRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	order, err := h.useCase.ChangeOrderStatus(
		r.Context(),
		orderID,
		principal.UserID,
		domain.OrderStatus(request.Status),
	)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrderResponse(order))
}

func writeOrders(w http.ResponseWriter, orders []domain.Order) {
	response := make([]orderResponse, 0, len(orders))
	for _, order := range orders {
		response = append(response, toOrderResponse(order))
	}
	writeJSON(w, http.StatusOK, response)
}

func toOrderResponse(order domain.Order) orderResponse {
	return orderResponse{
		ID:         order.ID,
		CakeID:     order.CakeID,
		CustomerID: order.CustomerID,
		SellerID:   order.SellerID,
		Price:      order.Price,
		Status:     string(order.Status),
		CreatedAt:  order.CreatedAt,
	}
}
