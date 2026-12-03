// Request-body size cap for the registry and public listeners (AUDIT P2-3).
//
// The registry (:8081) and public (:8080) ports are trusted-but-fallible: a
// game server or a gateway-forwarded client that sends an oversized JSON
// payload used to be buffered whole into memory with no upper bound. The
// Admin port is bounded separately by the audit middleware (maxRequestBody,
// 2 MiB), and the gRPC port inherits the transport's default message size,
// so only these two ports needed a cap.
package httpapi

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
)

// defaultMaxRequestBody bounds the request body on the registry and public
// listeners: 1 MiB is far above any payload these ports expect (register /
// heartbeat / directory writes) and keeps an oversized request from pinning
// memory. Requests beyond it get an explicit 413 rather than a misleading
// decode failure deeper in the handler.
const defaultMaxRequestBody = 1 << 20 // 1 MiB

// BodyCapMiddleware rejects requests whose body exceeds limit bytes with 413
// PAYLOAD_TOO_LARGE. Bodies at or under the limit are re-injected intact, so
// handlers still read the full payload. A limit of 0 disables the cap.
func BodyCapMiddleware(limit int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if limit <= 0 || r.Body == nil {
				next.ServeHTTP(w, r)
				return
			}
			// Stop reading one byte past the limit so an oversized body
			// never buffers more than limit+1 bytes, while a legitimate
			// body is captured whole for the handler.
			buf, err := io.ReadAll(io.LimitReader(r.Body, int64(limit)+1))
			if err != nil {
				// I/O failure: leave the body to the handler, which
				// reports the failure at its own layer.
				next.ServeHTTP(w, r)
				return
			}
			if len(buf) > limit {
				writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE",
					fmt.Sprintf("request body exceeds %d bytes", limit))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(buf))
			next.ServeHTTP(w, r)
		})
	}
}

// DefaultBodyLimit is the request-body bound the registry and public
// listeners enforce.
func DefaultBodyLimit() int { return defaultMaxRequestBody }
