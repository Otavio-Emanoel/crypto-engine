package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memoryRepo struct {
	mu    sync.RWMutex
	users map[string]*User
	seq   int
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{users: make(map[string]*User)}
}

func (m *memoryRepo) CreateUser(_ context.Context, u *User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.users {
		if existing.Email == u.Email {
			return ErrUserAlreadyExists
		}
	}
	m.seq++
	if u.ID == "" {
		u.ID = "user-" + string(rune('0'+m.seq))
	}
	cp := *u
	m.users[u.ID] = &cp
	return nil
}

func (m *memoryRepo) FindByEmail(_ context.Context, email string) (*User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, u := range m.users {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, ErrUserNotFound
}

func (m *memoryRepo) FindByID(_ context.Context, id string) (*User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[id]
	if !ok {
		return nil, ErrUserNotFound
	}
	cp := *u
	return &cp, nil
}

func TestRegisterAndLogin(t *testing.T) {
	svc := NewService(newMemoryRepo(), "test-secret", time.Hour)
	ctx := context.Background()

	user, token, err := svc.Register(ctx, "Otavio", "Otavio@Example.com", "secret123")
	require.NoError(t, err)
	assert.Equal(t, "otavio@example.com", user.Email)
	assert.NotEmpty(t, token)

	// Duplicate email fails
	_, _, err = svc.Register(ctx, "Otavio 2", "otavio@example.com", "secret123")
	assert.ErrorIs(t, err, ErrUserAlreadyExists)

	// Login succeeds
	loggedUser, loginToken, err := svc.Login(ctx, "otavio@example.com", "secret123")
	require.NoError(t, err)
	assert.Equal(t, user.ID, loggedUser.ID)
	assert.NotEmpty(t, loginToken)

	// Wrong password fails
	_, _, err = svc.Login(ctx, "otavio@example.com", "wrong")
	assert.ErrorIs(t, err, ErrInvalidCreds)
}

func TestAuthMiddleware(t *testing.T) {
	svc := NewService(newMemoryRepo(), "test-secret", time.Hour)
	_, token, err := svc.Register(context.Background(), "Otavio", "otavio@example.com", "secret123")
	require.NoError(t, err)

	protected := svc.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := UserIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(uid))
	}))

	// Missing token -> 401
	reqNoAuth := httptest.NewRequest(http.MethodGet, "/v1/scanner", nil)
	recNoAuth := httptest.NewRecorder()
	protected.ServeHTTP(recNoAuth, reqNoAuth)
	assert.Equal(t, http.StatusUnauthorized, recNoAuth.Code)

	// Valid Bearer token -> 200
	reqBearer := httptest.NewRequest(http.MethodGet, "/v1/scanner", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+token)
	recBearer := httptest.NewRecorder()
	protected.ServeHTTP(recBearer, reqBearer)
	assert.Equal(t, http.StatusOK, recBearer.Code)
	assert.NotEmpty(t, recBearer.Body.String())

	// Valid query token (for WebSocket) -> 200
	reqQuery := httptest.NewRequest(http.MethodGet, "/ws/scanner?token="+token, nil)
	recQuery := httptest.NewRecorder()
	protected.ServeHTTP(recQuery, reqQuery)
	assert.Equal(t, http.StatusOK, recQuery.Code)
}
