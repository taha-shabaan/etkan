// Package locale provides request-scoped locale propagation (e.g. from X-Locale, Accept-Language, or Academy default).
package locale

import "context"

const Default = "ar"

type (
	localeKey   struct{}
	explicitKey struct{}
)

// WithLocale returns a context carrying a default/fallback locale tag (e.g. "ar", "en").
func WithLocale(ctx context.Context, loc string) context.Context {
	return context.WithValue(ctx, localeKey{}, loc)
}

// WithExplicitLocale marks the locale in ctx as explicitly requested by the client (e.g. X-Locale or Accept-Language).
func WithExplicitLocale(ctx context.Context, loc string) context.Context {
	ctx = context.WithValue(ctx, localeKey{}, loc)
	return context.WithValue(ctx, explicitKey{}, true)
}

// IsExplicit reports whether the request carried an explicit client locale header.
func IsExplicit(ctx context.Context) bool {
	v, _ := ctx.Value(explicitKey{}).(bool)
	return v
}

// GetLocale extracts the locale from ctx. Returns Default ("ar") if absent.
func GetLocale(ctx context.Context) string {
	if loc, ok := ctx.Value(localeKey{}).(string); ok && loc != "" {
		return loc
	}
	return Default
}
