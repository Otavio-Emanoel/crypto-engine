package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"

	"github.com/andybalholm/brotli"
)

type compressedResponseWriter struct {
	http.ResponseWriter
	writer      io.Writer
	wroteHeader bool
}

func (w *compressedResponseWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(code)
}

func (w *compressedResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.writer.Write(b)
}

// CompressionMiddleware compresses HTTP responses using Brotli (preferred) or Gzip
// based on the client's Accept-Encoding header, skipping WebSocket upgrades.
func CompressionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			next.ServeHTTP(w, r)
			return
		}

		accept := strings.ToLower(r.Header.Get("Accept-Encoding"))
		w.Header().Add("Vary", "Accept-Encoding")

		switch {
		case strings.Contains(accept, "br"):
			w.Header().Set("Content-Encoding", "br")
			// Level 4 balances ~90% size reduction with sub-second compression on multi-MB scanner payloads.
			bw := brotli.NewWriterLevel(w, 4)
			defer bw.Close()
			next.ServeHTTP(&compressedResponseWriter{ResponseWriter: w, writer: bw}, r)

		case strings.Contains(accept, "gzip"):
			w.Header().Set("Content-Encoding", "gzip")
			gw := gzip.NewWriter(w)
			defer gw.Close()
			next.ServeHTTP(&compressedResponseWriter{ResponseWriter: w, writer: gw}, r)

		default:
			next.ServeHTTP(w, r)
		}
	})
}
