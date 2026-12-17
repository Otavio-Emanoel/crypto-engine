package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/auth"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime/collector"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubRepo struct {
	mu    sync.RWMutex
	users map[string]*auth.User
}

func newStubRepo() *stubRepo {
	return &stubRepo{users: make(map[string]*auth.User)}
}

func (s *stubRepo) CreateUser(_ context.Context, u *auth.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.users {
		if existing.Email == u.Email {
			return auth.ErrUserAlreadyExists
		}
	}
	if u.ID == "" {
		u.ID = "u-1"
	}
	cp := *u
	s.users[u.ID] = &cp
	return nil
}

func (s *stubRepo) FindByEmail(_ context.Context, email string) (*auth.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.users {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, auth.ErrUserNotFound
}

func (s *stubRepo) FindByID(_ context.Context, id string) (*auth.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return nil, auth.ErrUserNotFound
	}
	cp := *u
	return &cp, nil
}

func setupTestRouter() http.Handler {
	authSvc := auth.NewService(newStubRepo(), "test-secret", time.Hour)
	pipeline := realtime.NewPipeline(realtime.Config{
		MinSpreadThreshold: 0.1,
		MaxTickAgeMs:       60000,
		BroadcastInterval:  time.Second,
	}, authSvc.ResolveUserIDFromRequest)

	pipeline.Aggregator.Update(collector.Tick{
		Exchange:   "MEXC",
		Symbol:     "BTCUSDT",
		RawSymbol:  "BTC_USDT",
		MarketType: "SPOT",
		Bid:        50000,
		Ask:        50010,
		Ts:         time.Now().UnixMilli(),
	})

	h := NewHandler(authSvc, pipeline, func() bool { return true })
	return NewRouter(h, authSvc, pipeline, []string{"*"})
}

func TestAPIAuthAndScannerFlow(t *testing.T) {
	router := setupTestRouter()

	// 1. Health endpoint is public
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// 2. Protected /v1/scanner rejects unauthenticated calls
	reqUnauth := httptest.NewRequest(http.MethodGet, "/v1/scanner", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	assert.Equal(t, http.StatusUnauthorized, recUnauth.Code)

	// 3. Register returns token
	body, _ := json.Marshal(map[string]string{
		"name":     "Otavio",
		"email":    "otavio@example.com",
		"password": "password123",
	})
	reqReg := httptest.NewRequest(http.MethodPost, "/v1/auth/register", bytes.NewReader(body))
	recReg := httptest.NewRecorder()
	router.ServeHTTP(recReg, reqReg)
	require.Equal(t, http.StatusCreated, recReg.Code)

	var regResp struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(recReg.Body.Bytes(), &regResp))
	require.NotEmpty(t, regResp.Token)

	// 4. Protected /v1/scanner succeeds with Bearer token
	reqScan := httptest.NewRequest(http.MethodGet, "/v1/scanner", nil)
	reqScan.Header.Set("Authorization", "Bearer "+regResp.Token)
	recScan := httptest.NewRecorder()
	router.ServeHTTP(recScan, reqScan)
	assert.Equal(t, http.StatusOK, recScan.Code)

	// 5. Protected /v1/monitor/BTCUSDT returns seeded tick
	reqMon := httptest.NewRequest(http.MethodGet, "/v1/monitor/BTCUSDT", nil)
	reqMon.Header.Set("Authorization", "Bearer "+regResp.Token)
	recMon := httptest.NewRecorder()
	router.ServeHTTP(recMon, reqMon)
	assert.Equal(t, http.StatusOK, recMon.Code)
	assert.Contains(t, recMon.Body.String(), "MEXC")

	// 6. Protected /v1/symbols returns all tracked symbols
	reqSyms := httptest.NewRequest(http.MethodGet, "/v1/symbols", nil)
	reqSyms.Header.Set("Authorization", "Bearer "+regResp.Token)
	recSyms := httptest.NewRecorder()
	router.ServeHTTP(recSyms, reqSyms)
	assert.Equal(t, http.StatusOK, recSyms.Code)
	assert.Contains(t, recSyms.Body.String(), "BTCUSDT")

	// 7. Protected /v1/arbitrage/future/scanner (JSON & MessagePack)
	reqFutScan := httptest.NewRequest(http.MethodGet, "/v1/arbitrage/future/scanner?limit=100", nil)
	reqFutScan.Header.Set("Authorization", "Bearer "+regResp.Token)
	recFutScan := httptest.NewRecorder()
	router.ServeHTTP(recFutScan, reqFutScan)
	assert.Equal(t, http.StatusOK, recFutScan.Code)
	assert.Contains(t, recFutScan.Header().Get("Content-Type"), "application/json")

	reqMsgPack := httptest.NewRequest(http.MethodGet, "/v1/arbitrage/future/scanner?limit=100", nil)
	reqMsgPack.Header.Set("Authorization", "Bearer "+regResp.Token)
	reqMsgPack.Header.Set("Accept", "application/x-msgpack")
	recMsgPack := httptest.NewRecorder()
	router.ServeHTTP(recMsgPack, reqMsgPack)
	assert.Equal(t, http.StatusOK, recMsgPack.Code)
	assert.Contains(t, recMsgPack.Header().Get("Content-Type"), "application/x-msgpack")

	// 8. Protected /v1/arbitrage returns Monitor list
	reqArb := httptest.NewRequest(http.MethodGet, "/v1/arbitrage", nil)
	reqArb.Header.Set("Authorization", "Bearer "+regResp.Token)
	recArb := httptest.NewRecorder()
	router.ServeHTTP(recArb, reqArb)
	assert.Equal(t, http.StatusOK, recArb.Code)
}
