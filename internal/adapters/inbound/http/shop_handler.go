package http

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/domain/shop"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type ShopHandler struct {
	useCase inbound.ShopUseCase
	logger  *slog.Logger
}

func registerShopRoutes(router chi.Router, useCase inbound.ShopUseCase, tokens outbound.TokenService, logger *slog.Logger, uploadsDir string) {
	h := &ShopHandler{useCase: useCase, logger: logger}
	router.Route("/shop", func(r chi.Router) {
		r.Get("/cakes", h.ListCakes)
		r.Get("/cakes/{id}", h.GetCake)
		r.Get("/settings", h.GetSettings)
		r.Group(func(customer chi.Router) {
			customer.Use(Authenticate(tokens))
			customer.Use(RequireRole(domain.RoleCustomer))
			customer.Post("/orders", h.Checkout)
			customer.Post("/orders/quote", h.Quote)
			customer.Get("/orders/my", h.ListOrders)
			customer.Get("/orders/{id}", h.GetOrder)
		})
		r.Route("/admin", func(admin chi.Router) {
			admin.Use(Authenticate(tokens))
			admin.Use(RequireRole(domain.RoleAdmin))
			admin.Get("/cakes", h.ListCakes)
			admin.Get("/cakes/{id}", h.GetCake)
			admin.Post("/cakes", h.CreateCake)
			admin.Put("/cakes/{id}", h.UpdateCake)
			admin.Patch("/cakes/{id}", h.PatchCake)
			admin.Delete("/cakes/{id}", h.DeleteCake)
			admin.Put("/settings", h.UpdateSettings)
			admin.Get("/settings", h.GetSettings)
			admin.Get("/orders", h.ListOrders)
			admin.Get("/orders/{id}", h.GetOrder)
			admin.Patch("/orders/{id}/status", h.ChangeStatus)
			admin.Get("/customers", h.ListCustomers)
			admin.Get("/analytics", h.Analytics)
			admin.Post("/images", (&ImageHandler{directory: uploadsDir}).Upload)
		})
	})
}

func (h *ShopHandler) ListCakes(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := pagination(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	promo := false
	if value := q.Get("onPromo"); value != "" {
		var err error
		promo, err = strconv.ParseBool(value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid onPromo filter")
			return
		}
	}
	cakes, err := h.useCase.ListCakes(r.Context(), shop.CakeFilter{
		Query: q.Get("q"), Category: q.Get("category"), Tag: q.Get("tag"),
		Promo: promo, Sort: q.Get("sort"), Limit: limit, Offset: offset,
	})
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, cakes)
}

func (h *ShopHandler) GetCake(w http.ResponseWriter, r *http.Request) {
	id, ok := shopUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	cake, err := h.useCase.GetCake(r.Context(), id)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, cake)
}

func (h *ShopHandler) CreateCake(w http.ResponseWriter, r *http.Request) {
	h.saveCake(w, r, true)
}

func (h *ShopHandler) UpdateCake(w http.ResponseWriter, r *http.Request) {
	h.saveCake(w, r, false)
}

func (h *ShopHandler) saveCake(w http.ResponseWriter, r *http.Request, create bool) {
	var key uuid.UUID
	if create {
		var ok bool
		key, ok = shopIdempotencyKey(w, r)
		if !ok {
			return
		}
	}
	var request cakeWrite
	if err := decodeJSON(w, r, &request, "nameEn", "nameRu", "category", "pricePerKg"); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cake := request.cake()
	if !create {
		id, ok := shopUUID(w, chi.URLParam(r, "id"))
		if !ok {
			return
		}
		cake.ID = id
	}
	var result shop.Cake
	var err error
	if create {
		principal, _ := PrincipalFromContext(r.Context())
		result, err = h.useCase.CreateCake(r.Context(), principal.UserID, key, cake)
	} else {
		result, err = h.useCase.UpdateCake(r.Context(), cake)
	}
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	status := http.StatusOK
	if create {
		status = http.StatusCreated
	}
	writeJSON(w, status, result)
}

func (h *ShopHandler) DeleteCake(w http.ResponseWriter, r *http.Request) {
	id, ok := shopUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if err := h.useCase.DeleteCake(r.Context(), id); err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ShopHandler) PatchCake(w http.ResponseWriter, r *http.Request) {
	id, ok := shopUUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var patch shop.CakePatch
	if err := decodeJSON(w, r, &patch); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cake, err := h.useCase.PatchCake(r.Context(), id, patch)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, cake)
}

func (h *ShopHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.useCase.GetSettings(r.Context())
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (h *ShopHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var settings shop.Settings
	if err := decodeJSON(
		w, r, &settings, "promoEnabled", "discountPercent", "deliveryFee",
		"freeDeliveryFrom", "openTime", "closeTime", "contactPhone",
	); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	result, err := h.useCase.UpdateSettings(r.Context(), settings)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *ShopHandler) Checkout(w http.ResponseWriter, r *http.Request) {
	key, ok := shopIdempotencyKey(w, r)
	if !ok {
		return
	}
	var input shop.Checkout
	if err := decodeJSON(w, r, &input, "customerName", "phone", "isDelivery", "dateTime", "items"); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	order, err := h.useCase.Checkout(r.Context(), principal.UserID, key, input)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, order)
}

func (h *ShopHandler) Quote(w http.ResponseWriter, r *http.Request) {
	var input shop.Checkout
	if err := decodeJSON(w, r, &input, "customerName", "phone", "isDelivery", "dateTime", "items"); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if input.QuoteID != nil {
		writeError(w, http.StatusBadRequest, "quoteId is not accepted when requesting a quote")
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	quote, err := h.useCase.Quote(r.Context(), principal.UserID, input)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, quote)
}

func (h *ShopHandler) ListOrders(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := pagination(w, r)
	if !ok {
		return
	}
	from, fromOK := queryMillis(w, r, "from")
	if !fromOK {
		return
	}
	to, toOK := queryMillis(w, r, "to")
	if !toOK {
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	customerID := principal.UserID
	if principal.Role == domain.RoleAdmin {
		customerID = uuid.Nil
	}
	orders, err := h.useCase.ListOrders(r.Context(), customerID, shop.OrderFilter{
		Status: shop.Status(r.URL.Query().Get("status")), From: from, To: to, Limit: limit, Offset: offset,
	})
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, orders)
}

func (h *ShopHandler) GetOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := shopOrderID(w, r)
	if !ok {
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	customerID := principal.UserID
	if principal.Role == domain.RoleAdmin {
		customerID = uuid.Nil
	}
	order, err := h.useCase.GetOrder(r.Context(), id, customerID)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *ShopHandler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := shopOrderID(w, r)
	if !ok {
		return
	}
	var input struct {
		Status shop.Status `json:"status"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	order, err := h.useCase.ChangeStatus(r.Context(), id, input.Status)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *ShopHandler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := pagination(w, r)
	if !ok {
		return
	}
	customers, err := h.useCase.ListCustomers(r.Context(), limit, offset)
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, customers)
}

func (h *ShopHandler) Analytics(w http.ResponseWriter, r *http.Request) {
	result, err := h.useCase.Analytics(r.Context())
	if err != nil {
		writeUseCaseError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func pagination(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	limit, offset := 100, 0
	var err error
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
	}
	if err != nil || limit < 1 || limit > 500 {
		writeError(w, http.StatusBadRequest, "limit must be between 1 and 500")
		return 0, 0, false
	}
	if value := r.URL.Query().Get("offset"); value != "" {
		offset, err = strconv.Atoi(value)
	}
	if err != nil || offset < 0 || offset > 10000000 {
		writeError(w, http.StatusBadRequest, "offset must be between 0 and 10000000")
		return 0, 0, false
	}
	return limit, offset, true
}

func shopUUID(w http.ResponseWriter, value string) (uuid.UUID, bool) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		writeError(w, http.StatusBadRequest, "a nonzero UUID is required")
		return uuid.Nil, false
	}
	return id, true
}

func shopIdempotencyKey(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) != 1 {
		writeCodeError(w, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key must contain one nonzero UUID")
		return uuid.Nil, false
	}
	id, err := uuid.Parse(values[0])
	if err != nil || id == uuid.Nil {
		writeCodeError(w, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", "Idempotency-Key must contain one nonzero UUID")
		return uuid.Nil, false
	}
	return id, true
}

func shopOrderID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid order id")
		return 0, false
	}
	return id, true
}

func queryMillis(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return 0, true
	}
	result, err := strconv.ParseInt(value, 10, 64)
	if err != nil || result < 0 || result > 253402300799999 {
		writeError(w, http.StatusBadRequest, "invalid "+key+" timestamp: expected epoch milliseconds")
		return 0, false
	}
	return result, true
}
