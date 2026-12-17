package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompressionMiddleware(t *testing.T) {
	payload := strings.Repeat(`{"symbol":"BTCUSDT","spread":1.25},`, 20)
	handler := CompressionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))

	// 1. Brotli preferred when br & gzip are both accepted
	reqBr := httptest.NewRequest(http.MethodGet, "/v1/scanner", nil)
	reqBr.Header.Set("Accept-Encoding", "gzip, deflate, br")
	recBr := httptest.NewRecorder()
	handler.ServeHTTP(recBr, reqBr)

	assert.Equal(t, "br", recBr.Header().Get("Content-Encoding"))
	brReader := brotli.NewReader(recBr.Body)
	decodedBr, err := io.ReadAll(brReader)
	require.NoError(t, err)
	assert.Equal(t, payload, string(decodedBr))

	// 2. Gzip when only gzip is accepted
	reqGz := httptest.NewRequest(http.MethodGet, "/v1/scanner", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	recGz := httptest.NewRecorder()
	handler.ServeHTTP(recGz, reqGz)

	assert.Equal(t, "gzip", recGz.Header().Get("Content-Encoding"))
	gzReader, err := gzip.NewReader(recGz.Body)
	require.NoError(t, err)
	defer gzReader.Close()
	decodedGz, err := io.ReadAll(gzReader)
	require.NoError(t, err)
	assert.Equal(t, payload, string(decodedGz))

	// 3. Plain when Accept-Encoding is absent
	reqPlain := httptest.NewRequest(http.MethodGet, "/v1/scanner", nil)
	recPlain := httptest.NewRecorder()
	handler.ServeHTTP(recPlain, reqPlain)
	assert.Empty(t, recPlain.Header().Get("Content-Encoding"))
	assert.Equal(t, payload, recPlain.Body.String())

	// 4. WebSocket upgrade bypasses compression
	reqWS := httptest.NewRequest(http.MethodGet, "/ws/scanner", nil)
	reqWS.Header.Set("Upgrade", "websocket")
	reqWS.Header.Set("Accept-Encoding", "br, gzip")
	recWS := httptest.NewRecorder()
	handler.ServeHTTP(recWS, reqWS)
	assert.Empty(t, recWS.Header().Get("Content-Encoding"))
}
