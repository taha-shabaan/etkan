package requestctx

import (
	"context"

	"github.com/etkan/server/internal/shared/contracts/auth"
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
