package middleware

import (
	"net/http"

	"github.com/go-chi/cors"
)

// // CORS returns a configured CORS middleware.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	opts := cors.Options{
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Academy-Slug", "X-Locale", "X-Request-ID"},
		ExposedHeaders:   []string{"X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}

	// 	// Browsers reject Allow-Origin: * with credentials; reflect the request origin instead.
	if len(allowedOrigins) == 1 && allowedOrigins[0] == "*" {
		opts.AllowOriginFunc = func(_ *http.Request, origin string) bool {
			return origin != ""
		}
	} else {
		opts.AllowedOrigins = allowedOrigins
	}

	return cors.Handler(opts)
}
