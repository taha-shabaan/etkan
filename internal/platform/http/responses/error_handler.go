package responses

import (
	"errors"
	"net/http"

	"github.com/etkan/server/internal/platform/http/requestctx"
	domainerrors "github.com/etkan/server/internal/shared/domain/errors"
	"github.com/etkan/server/internal/shared/i18n"
)

// HandleDomainError maps domain errors to localized HTTP responses.
func HandleDomainError(w http.ResponseWriter, r *http.Request, err error, t i18n.Translator) {
	loc := requestctx.GetLocale(r.Context())

	switch {
	case domainerrors.IsNotFound(err):
		var nfe *domainerrors.NotFoundError
		if errors.As(err, &nfe) {
			msg := t.T(loc, nfe.Key, map[string]string{
				"Entity": nfe.Entity,
				"ID":     nfe.ID,
			})
			Error(w, r, http.StatusNotFound, CodeNotFound, msg)
			return
		}
		Error(w, r, http.StatusNotFound, CodeNotFound, err.Error())

	case domainerrors.IsConflict(err):
		var ce *domainerrors.ConflictError
		if errors.As(err, &ce) && ce.Key != "" {
			Error(w, r, http.StatusConflict, CodeConflict, t.T(loc, ce.Key))
			return
		}
		Error(w, r, http.StatusConflict, CodeConflict, err.Error())

	case domainerrors.IsValidation(err):
		var ve *domainerrors.ValidationError
		if errors.As(err, &ve) {
			if len(ve.Fields) > 0 {
				fields := make([]FieldError, len(ve.Fields))
				for i, f := range ve.Fields {
					var params map[string]string
					if f.Params != nil {
						params = f.Params
					} else if f.Field != "" {
						params = map[string]string{"Field": f.Field}
					}

					fields[i] = FieldError{
						Field:   f.Field,
						Message: t.T(loc, f.Key, params),
					}
				}

				msg := ve.Message
				if ve.Key != "" {
					msg = t.T(loc, ve.Key)
				}

				ValidationError(w, r, msg, fields)
				return
			}

			if ve.Key != "" {
				Error(w, r, http.StatusUnprocessableEntity, CodeValidation, t.T(loc, ve.Key))
				return
			}
		}
		Error(w, r, http.StatusUnprocessableEntity, CodeValidation, err.Error())

	case domainerrors.IsUnauthorized(err):
		var ue *domainerrors.UnauthorizedError
		if errors.As(err, &ue) && ue.Key != "" {
			Error(w, r, http.StatusUnauthorized, CodeUnauthorized, t.T(loc, ue.Key))
			return
		}
		Error(w, r, http.StatusUnauthorized, CodeUnauthorized, err.Error())

	case domainerrors.IsForbidden(err):
		var fe *domainerrors.ForbiddenError
		if errors.As(err, &fe) && fe.Key != "" {
			Error(w, r, http.StatusForbidden, CodeForbidden, t.T(loc, fe.Key))
			return
		}
		Error(w, r, http.StatusForbidden, CodeForbidden, err.Error())

	default:
		Error(w, r, http.StatusInternalServerError, CodeInternal, t.T(loc, i18n.MsgCommonInternalError))
	}
}

// ValidationErrorKey writes a 422 with a localized top-level message.
func ValidationErrorKey(w http.ResponseWriter, r *http.Request, t i18n.Translator, key i18n.MessageKey, params map[string]string) {
	loc := requestctx.GetLocale(r.Context())
	ValidationError(w, r, t.T(loc, key, params), nil)
}

// ErrorKey writes a localized error response.
func ErrorKey(w http.ResponseWriter, r *http.Request, status int, code string, t i18n.Translator, key i18n.MessageKey, params map[string]string) {
	loc := requestctx.GetLocale(r.Context())
	Error(w, r, status, code, t.T(loc, key, params))
}

// SuccessMessage returns a localized success message map.
func SuccessMessage(r *http.Request, t i18n.Translator, key i18n.MessageKey) map[string]string {
	loc := requestctx.GetLocale(r.Context())
	return map[string]string{"message": t.T(loc, key)}
}