package middleware

import (
	"net/http"

	"github.com/etkan/server/internal/platform/http/responses"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/etkan/server/internal/shared/i18n"
	"github.com/etkan/server/internal/shared/kernel/tenant"
	"github.com/gin-gonic/gin"
)

// RequirePermission enforces Academy-scoped RBAC authorization on protected routes (ADR-0006).
// It verifies both that the authenticated principal belongs to the resolved Academy subdomain
// and that the union of their assigned Roles includes permissionCode.
func RequirePermission(permissionCode string, t i18n.Translator) gin.HandlerFunc {
	return func(c *gin.Context) {
		ac, ok := auth.Get(c.Request.Context())
		if !ok {
			responses.ErrorKey(c.Writer, c.Request,
				http.StatusUnauthorized,
				responses.CodeUnauthorized,
				t,
				i18n.MsgErrAuthenticationRequired,
				nil,
			)
			c.Abort()
			return
		}

		if resolvedTenant := tenant.GetTenantID(c.Request.Context()); resolvedTenant != "" && ac.GetTenantID().String() != resolvedTenant {
			responses.ErrorKey(c.Writer, c.Request,
				http.StatusForbidden,
				responses.CodeForbidden,
				t,
				i18n.MsgErrCannotAccessAnotherTenant,
				nil,
			)
			c.Abort()
			return
		}

		if permissionCode == "saas.billing" && string(ac.GetUserType()) == "child_profile" {
			responses.Error(c.Writer, c.Request,
				http.StatusForbidden,
				responses.CodeForbidden,
				"child profiles cannot access billing",
			)
			c.Abort()
			return
		}

		if !ac.HasPermission(permissionCode) {
			responses.Error(c.Writer, c.Request,
				http.StatusForbidden,
				responses.CodeForbidden,
				"missing required permission: "+permissionCode,
			)
			c.Abort()
			return
		}

		c.Next()
	}
}
