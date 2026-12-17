package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Otavio-Emanoel/crypto-engine/internal/auth"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/engine"
	"github.com/Otavio-Emanoel/crypto-engine/pkg/constants"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	auth     *auth.Service
	pipeline *realtime.Pipeline
	mongoOK  func() bool
}

func NewHandler(authSvc *auth.Service, pipeline *realtime.Pipeline, mongoOK func() bool) *Handler {
	return &Handler{
		auth:     authSvc,
		pipeline: pipeline,
		mongoOK:  mongoOK,
	}
}

type authRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	mongoHealthy := false
	if h.mongoOK != nil {
		mongoHealthy = h.mongoOK()
	}

	status := "healthy"
	if !mongoHealthy {
		status = "degraded"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  status,
		"mongo":   mongoHealthy,
		"metrics": h.pipeline.GetMetrics(),
	})
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	user, token, err := h.auth.Register(r.Context(), req.Name, req.Email, req.Password)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, auth.ErrUserAlreadyExists) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"token": token,
		"user":  user,
	})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	user, token, err := h.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  user,
	})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserIDFromContext(r.Context())
	user, err := h.auth.GetUserByID(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) Scanner(w http.ResponseWriter, r *http.Request) {
	opps := h.pipeline.GetLatestOpportunities()

	minSpreadRaw := strings.TrimSpace(r.URL.Query().Get("minSpread"))
	symbolFilter := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("symbol")))
	typeFilter := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("type")))
	limitRaw := strings.TrimSpace(r.URL.Query().Get("limit"))

	var minSpread float64
	hasMinSpread := false
	if minSpreadRaw != "" {
		if parsed, err := strconv.ParseFloat(minSpreadRaw, 64); err == nil {
			minSpread = parsed
			hasMinSpread = true
		}
	}

	filtered := make([]engine.Opportunity, 0, len(opps))
	for _, opp := range opps {
		if hasMinSpread && opp.EntrySpread < minSpread {
			continue
		}
		if symbolFilter != "" && !strings.Contains(strings.ToUpper(opp.Symbol+opp.Currency), symbolFilter) {
			continue
		}
		if typeFilter != "" && strings.ToUpper(opp.Type) != typeFilter {
			continue
		}
		filtered = append(filtered, opp)
	}

	if limitRaw != "" {
		if limit, err := strconv.Atoi(limitRaw); err == nil && limit > 0 && limit < len(filtered) {
			filtered = filtered[:limit]
		}
	}

	writeJSON(w, http.StatusOK, engine.BuildPayload(filtered))
}

func (h *Handler) MonitorSymbol(w http.ResponseWriter, r *http.Request) {
	symbol := chi.URLParam(r, "symbol")
	if strings.TrimSpace(symbol) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "symbol is required"})
		return
	}

	ticks, opps := h.pipeline.GetSymbolMonitor(symbol)
	writeJSON(w, http.StatusOK, map[string]any{
		"symbol":        strings.ToUpper(symbol),
		"ticks":         ticks,
		"opportunities": opps,
	})
}

func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.pipeline.GetMetrics())
}

func (h *Handler) Exchanges(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"exchanges": constants.SupportedExchanges(),
	})
}

func (h *Handler) Symbols(w http.ResponseWriter, r *http.Request) {
	symbols := h.pipeline.GetAvailableSymbols()
	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(symbols),
		"symbols": symbols,
	})
}
