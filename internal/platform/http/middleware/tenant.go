package middleware

import (
	"net/http"
)

// HeaderTenantID is the HTTP header key for tenant identification (legacy, replaced by JWT).
const HeaderTenantID = "X-Tenant-ID"

// TenantContext is a no-op pass-through. In Phase 1, tenant context is set by RequireAuth
// from the JWT's tid claim. Public auth resolves workspace context from email login or tenant-selection JWT.
// in the request body and resolve it server-side.
func TenantContext(next http.Handler) http.Handler {
	return next
}
