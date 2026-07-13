package middleware



import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/etkan/server/internal/platform/http/requestctx"
	"github.com/etkan/server/internal/platform/http/responses"
	"github.com/etkan/server/internal/shared/i18n"
)

// // Recovery catches panics, logs the stack trace, and returns a clean 500 JSON error.
func Recovery(logger *slog.Logger, t i18n.Translator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("panic recovered",
						"error", rec,
						"stack", string(debug.Stack()),
						"request_id", requestctx.GetRequestID(r.Context()),
						"method", r.Method,
						"path", r.URL.Path,
					)
					responses.ErrorKey(w, r, http.StatusInternalServerError, responses.CodeInternal, t, i18n.MsgCommonInternalError, nil)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
