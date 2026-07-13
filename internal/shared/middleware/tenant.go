package middleware

import (
	"net/http"

	authcontracts "github.com/etkan/server/internal/modules/auth/contracts"
	"github.com/gin-gonic/gin"
)

func RequireTenant() gin.HandlerFunc {
	return func(c *gin.Context) {
		value, exists := c.Get(PrincipalKey)
		if !exists {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}

		principal := value.(authcontracts.Principal)
		if orgID := c.Param("org_id"); orgID != "" && orgID != principal.OrgID {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "tenant mismatch"})
			return
		}

		c.Next()
	}
}
