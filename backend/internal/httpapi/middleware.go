package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"factiq/internal/domain"

	chimw "github.com/go-chi/chi/v5/middleware"
)

// TokenParser validates access tokens.
type TokenParser interface {
	Parse(token string) (domain.User, error)
}

type userContextKey struct{}

func authenticate(tokens TokenParser, session SessionCookie) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := session.token(r)
			if !ok {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			user, err := tokens.Parse(token)
			if err != nil {
				http.Error(w, `{"error":"invalid token"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, user)))
		})
	}
}

// requirePermission rejects authenticated users for whom allowed is false.
func requirePermission(allowed func(domain.User) bool, message string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !allowed(userFrom(r.Context())) {
				writeError(w, http.StatusForbidden, message)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// userFrom returns the authenticated user. Without one it returns the zero
// User, which has no PII access.
func userFrom(ctx context.Context) domain.User {
	user, _ := ctx.Value(userContextKey{}).(domain.User)
	return user
}

func requestID(r *http.Request) string {
	return chimw.GetReqID(r.Context())
}

// requestLogger writes one structured line per request. The query string is
// left out on purpose because it can carry personal data.
func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				logger.InfoContext(r.Context(), "http request",
					"request_id", requestID(r),
					"method", r.Method,
					"path", r.URL.Path,
					"status", ww.Status(),
					"bytes", ww.BytesWritten(),
					"duration_ms", time.Since(start).Milliseconds(),
					"remote_addr", r.RemoteAddr,
					"client_addr", clientFrom(r.Context()),
				)
			}()
			next.ServeHTTP(ww, r)
		})
	}
}

// securityHeaders marks responses as non-sniffable and non-cacheable, since
// they can contain personal data.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
