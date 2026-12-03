package http

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Sneypsleep90/mascake-api/internal/domain"
	"github.com/Sneypsleep90/mascake-api/internal/ports/inbound"
	"github.com/Sneypsleep90/mascake-api/internal/ports/outbound"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func NewRouter(
	logger *slog.Logger,
	authUseCase inbound.AuthUseCase,
	cakeUseCase inbound.CakeUseCase,
	orderUseCase inbound.OrderUseCase,
	tokens outbound.TokenService,
	shopUseCase inbound.ShopUseCase,
	uploadsDir string,
) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	router.Use(requestLogger(logger))
	router.Use(middleware.Timeout(30 * time.Second))
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "route not found")
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	})
	router.Get("/uploads/{name}", (&ImageHandler{directory: uploadsDir}).Serve)

	router.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	authHandler := NewAuthHandler(authUseCase, logger)
	cakeHandler := NewCakeHandler(cakeUseCase, logger)
	orderHandler := NewOrderHandler(orderUseCase, logger)
	router.Route("/api/v1", func(api chi.Router) {
		registerShopRoutes(api, shopUseCase, tokens, logger, uploadsDir)
		api.Group(func(profile chi.Router) {
			profile.Use(Authenticate(tokens))
			profile.Get("/me", authHandler.GetProfile)
			profile.Patch("/me", authHandler.UpdateProfile)
		})
		api.Route("/auth", func(auth chi.Router) {
			auth.Post("/register", authHandler.Register)
			auth.Post("/login", authHandler.Login)
		})

		api.Get("/cakes", cakeHandler.ListCatalog)
		api.Get("/cakes/{id}", cakeHandler.GetByID)

		api.Group(func(customer chi.Router) {
			customer.Use(Authenticate(tokens))
			customer.Use(RequireRole(domain.RoleCustomer))
			customer.Post("/orders", orderHandler.Create)
			customer.Get("/orders/my", orderHandler.ListMyOrders)
		})

		api.Group(func(seller chi.Router) {
			seller.Use(Authenticate(tokens))
			seller.Use(RequireRole(domain.RoleSeller))
			seller.Post("/seller/cakes", cakeHandler.Create)
			seller.Get("/seller/cakes", cakeHandler.ListSellerCakes)
			seller.Get("/seller/orders", orderHandler.ListSellerOrders)
			seller.Patch("/seller/orders/{id}/status", orderHandler.ChangeStatus)
		})
	})

	return router
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			startedAt := time.Now()
			response := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(response, r)
			logger.Info(
				"HTTP request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", response.status,
				"duration", time.Since(startedAt),
			)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	return w.ResponseWriter.Write(body)
}
