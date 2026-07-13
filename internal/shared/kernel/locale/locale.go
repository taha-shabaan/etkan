// Package locale provides request-scoped locale propagation (e.g. from Accept-Language).
package locale

import "context"

const Default = "en"

type localeKey struct{}

// WithLocale returns a context carrying the given locale tag (e.g. "en", "ar").
func WithLocale(ctx context.Context, loc string) context.Context {
	return context.WithValue(ctx, localeKey{}, loc)
}

// GetLocale extracts the locale from ctx. Returns Default if absent.
func GetLocale(ctx context.Context) string {
	if loc, ok := ctx.Value(localeKey{}).(string); ok && loc != "" {
		return loc
	}
	return Default
}
