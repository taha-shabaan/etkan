// Package tenant provides Go-level tenant context propagation (e.g. request-scoped tenant ID string).
// Tenant isolation for data access is enforced in repositories via explicit tenant_id query parameters.
package tenant

import (
	"context"
	"fmt"
)

type tenantIDKey struct{}

// WithTenantID returns a context carrying the given tenant ID.
func WithTenantID(ctx context.Context, tenantID string) context.Context {
	return context.WithValue(ctx, tenantIDKey{}, tenantID)
}

// GetTenantID extracts the tenant ID from ctx. Returns "" if absent.
func GetTenantID(ctx context.Context) string {
	if id, ok := ctx.Value(tenantIDKey{}).(string); ok {
		return id
	}
	return ""
}

// RequireTenantID returns an error if the context has no tenant ID.
func RequireTenantID(ctx context.Context) error {
	if GetTenantID(ctx) == "" {
		return fmt.Errorf("tenant context required but not found")
	}
	return nil
}
