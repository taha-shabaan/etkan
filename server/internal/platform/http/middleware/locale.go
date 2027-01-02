package middleware

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/etkan/server/internal/shared/kernel/locale"
)

const (
	// HeaderAcceptLanguage is the standard locale negotiation header.
	HeaderAcceptLanguage = "Accept-Language"
	// HeaderLocale is an optional override for API clients.
	HeaderLocale = "X-Locale"
)

var supportedLocales = map[string]struct{}{
	"en": {},
	"ar": {},
}

// Locale parses Accept-Language (and optional X-Locale) and stores the locale in context.
func Locale(defaultLang string) func(http.Handler) http.Handler {
	if defaultLang == "" {
		defaultLang = locale.Default
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lang, explicit := resolveLocale(r, defaultLang)
			var ctx = r.Context()
			if explicit {
				ctx = locale.WithExplicitLocale(ctx, lang)
			} else {
				ctx = locale.WithLocale(ctx, lang)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func resolveLocale(r *http.Request, defaultLang string) (string, bool) {
	if override := strings.TrimSpace(r.Header.Get(HeaderLocale)); override != "" {
		if loc := matchSupported(normalizeTag(override)); loc != "" {
			return loc, true
		}
	}

	if best := parseAcceptLanguage(r.Header.Get(HeaderAcceptLanguage)); best != "" {
		return best, true
	}
	return defaultLang, false
}

func parseAcceptLanguage(header string) string {
	if header == "" {
		return ""
	}

	type candidate struct {
		tag     string
		quality float64
		order   int
	}

	var candidates []candidate
	for i, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tag := part
		q := 1.0
		if idx := strings.Index(part, ";"); idx >= 0 {
			tag = strings.TrimSpace(part[:idx])
			qPart := strings.TrimSpace(part[idx+1:])
			if strings.HasPrefix(strings.ToLower(qPart), "q=") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(qPart[2:]), 64); err == nil {
					q = parsed
				}
			}
		}
		candidates = append(candidates, candidate{
			tag:     normalizeTag(tag),
			quality: q,
			order:   i,
		})
	}

	bestQ := -1.0
	bestOrder := 0
	bestTag := ""
	for _, c := range candidates {
		if c.quality <= 0 {
			continue
		}
		matched := matchSupported(c.tag)
		if matched == "" {
			continue
		}
		if c.quality > bestQ || (c.quality == bestQ && c.order < bestOrder) || bestTag == "" {
			bestQ = c.quality
			bestOrder = c.order
			bestTag = matched
		}
	}
	return bestTag
}

func normalizeTag(tag string) string {
	tag = strings.TrimSpace(strings.ToLower(tag))
	if tag == "" {
		return ""
	}
	if idx := strings.IndexAny(tag, "-_"); idx >= 0 {
		tag = tag[:idx]
	}
	return tag
}

func matchSupported(tag string) string {
	if tag == "" {
		return ""
	}
	if _, ok := supportedLocales[tag]; ok {
		return tag
	}
	return ""
}
