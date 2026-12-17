package api

import (
	"net/http"

	"github.com/Otavio-Emanoel/crypto-engine/internal/api/middleware"
	"github.com/Otavio-Emanoel/crypto-engine/internal/auth"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime"
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func NewRouter(h *Handler, authSvc *auth.Service, pipeline *realtime.Pipeline, allowedOrigins []string) http.Handler {
	r := chi.NewRouter()

	r.Use(chiMiddleware.Recoverer)
	r.Use(chiMiddleware.RealIP)
	r.Use(middleware.CompressionMiddleware)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Public endpoints
	r.Get("/health", h.Health)
	r.Get("/v1/exchanges", h.Exchanges)
	r.Post("/v1/auth/register", h.Register)
	r.Post("/v1/auth/login", h.Login)

	// WebSocket endpoints (validates JWT via Bearer header or ?token= query param)
	r.Get("/ws/scanner", pipeline.Dispatcher.HandleWebsocket)
	r.Get("/ws/v2/monitor", pipeline.Dispatcher.HandleWebsocket)

	// Protected REST endpoints
	r.Group(func(r chi.Router) {
		r.Use(authSvc.Middleware)
		r.Get("/v1/auth/me", h.Me)
		r.Get("/v1/scanner", h.Scanner)
		r.Get("/v1/arbitrage", h.GetArbitrage)
		r.Get("/v1/arbitrage/future/scanner", h.GetFutureScanner)
		r.Get("/v1/symbols", h.Symbols)
		r.Get("/v1/monitor/{symbol}", h.MonitorSymbol)
		r.Get("/v1/metrics", h.Metrics)
	})

	return r
}
