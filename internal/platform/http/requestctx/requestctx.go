package requestctx

import (
	"context"

	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/etkan/server/internal/shared/kernel/locale"
	"github.com/etkan/server/internal/shared/kernel/tenant"
)

type requestIDKey struct{}

// SetRequestID stores the request ID in context.
func SetRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// GetRequestID extracts the request ID from context.
func GetRequestID(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}
	return ""
}

// GetTenantID extracts the tenant ID from context (single source of truth in shared/kernel/tenant).
func GetTenantID(ctx context.Context) string {
	return tenant.GetTenantID(ctx)
}

// GetUserID extracts the authenticated user ID from context.
func GetUserID(ctx context.Context) string {
	ac, ok := auth.Get(ctx)
	if !ok {
		return ""
	}
	return ac.GetUserID().String()
}

// GetPermissions extracts the user's permissions from context.
func GetPermissions(ctx context.Context) []string {
	ac, ok := auth.Get(ctx)
	if !ok {
		return nil
	}
	return ac.GetPermissions()
}

// GetLocale extracts the request locale from context.
func GetLocale(ctx context.Context) string {
	return locale.GetLocale(ctx)
}
