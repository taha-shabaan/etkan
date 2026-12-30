package middleware

import (
	"errors"
	"net"
	"net/http"
	"strings"

	orgcontracts "github.com/etkan/server/internal/modules/organization/contracts"
	orgdomain "github.com/etkan/server/internal/modules/organization/domain"
	"github.com/etkan/server/internal/shared/kernel/tenant"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	// HeaderAcademySlug optionally asserts the Academy slug for mismatch checks.
	HeaderAcademySlug = "X-Academy-Slug"
	// ContextAcademyKey stores the resolved OrgView on the Gin context.
	ContextAcademyKey = "academy"
)

// ExtractSubdomain extracts the Academy slug from a Host header matching
// `{slug}.{baseDomain}` or `{slug}.localhost` (ignoring optional port).
func ExtractSubdomain(host, baseDomain string) (string, bool) {
	h := host
	if stripped, _, err := net.SplitHostPort(host); err == nil {
		h = stripped
	}
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
	base := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(baseDomain), "."))

	for _, suffix := range []string{"." + base, ".localhost"} {
		if suffix == "." {
			continue
		}
		if strings.HasSuffix(h, suffix) {
			sub := strings.TrimSuffix(h, suffix)
			if sub == "" || strings.Contains(sub, ".") {
				return "", false
			}
			return sub, true
		}
	}
	return "", false
}

// ResolveAcademySubdomain enforces ADR-0003 subdomain multi-tenancy on Academy-scoped routes.
// - Missing or unknown Academy subdomain returns 404.
// - Mismatched X-Academy-Slug header returns 403 without leaking cross-tenant data.
func ResolveAcademySubdomain(orgs orgcontracts.Facade, baseDomain string) gin.HandlerFunc {
	return func(c *gin.Context) {
		slug, ok := ExtractSubdomain(c.Request.Host, baseDomain)
		if !ok {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "academy subdomain not found"})
			return
		}

		if headerSlug := strings.ToLower(strings.TrimSpace(c.GetHeader(HeaderAcademySlug))); headerSlug != "" && headerSlug != slug {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "academy tenant mismatch"})
			return
		}

		if _, err := orgdomain.ValidateSlug(slug); err != nil {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "academy not found"})
			return
		}

		org, err := orgs.ResolveSlug(c.Request.Context(), slug)
		if err != nil {
			if errors.Is(err, orgdomain.ErrNotFound) {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "academy not found"})
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve academy"})
			return
		}

		if _, err := uuid.Parse(org.ID); err == nil {
			ctx := tenant.WithTenantID(c.Request.Context(), org.ID)
			c.Request = c.Request.WithContext(ctx)
		}
		c.Set(ContextAcademyKey, org)
		c.Next()
	}
}
