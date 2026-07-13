package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/etkan/server/internal/platform/http/responses"
	"github.com/etkan/server/internal/platform/security/ratelimit"
	"github.com/etkan/server/internal/shared/i18n"
)

// // RateLimit applies rate limiting to a handler using the given key prefix and config.
func RateLimit(limiter *ratelimit.Limiter, keyPrefix string, cfg ratelimit.Config, t i18n.Translator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := extractIP(r)
			key := fmt.Sprintf("rl:%s:%s", keyPrefix, ip)

			result, err := limiter.Allow(r.Context(), key, cfg)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			if !result.Allowed {
				responses.ErrorKey(w, r, http.StatusTooManyRequests, "RATE_LIMITED", t, i18n.MsgErrTooManyRequests, nil)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func extractIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.SplitN(xff, ",", 2)
		return strings.TrimSpace(parts[0])
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	return r.RemoteAddr
}
