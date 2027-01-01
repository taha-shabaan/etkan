package middleware

import (
	"net/http"

	"github.com/etkan/server/internal/platform/http/requestctx"
	"github.com/etkan/server/internal/shared/contracts/idgen"
)

// // HeaderRequestID is the HTTP header key for request correlation IDs.
const HeaderRequestID = "X-Request-ID"

// // RequestID generates a UUID v7 per request, injects it into context, and sets the response header.
func RequestID(gen idgen.Generator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := r.Header.Get(HeaderRequestID)
			if id == "" {
				id = gen.NewID().String()
			}
			w.Header().Set(HeaderRequestID, id)
			ctx := requestctx.SetRequestID(r.Context(), id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
