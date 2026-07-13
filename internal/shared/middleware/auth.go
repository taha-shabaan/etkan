package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	authcontracts "github.com/etkan/server/internal/modules/auth/contracts"
)

const PrincipalKey = "principal"

func Auth(authFacade authcontracts.Facade) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		raw, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || strings.TrimSpace(raw) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}

		principal, err := authFacade.VerifyAccessToken(c.Request.Context(), raw)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}

		c.Set(PrincipalKey, principal)
		c.Next()
	}
}
