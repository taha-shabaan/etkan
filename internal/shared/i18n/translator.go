package i18n

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"text/template"
)

//go:embed locales/*.json
var localeFS embed.FS

// Translator resolves message keys to localized strings.
type Translator interface {
	T(locale string, key MessageKey, params ...map[string]string) string
}

// SupportedLocales lists locales with embedded translation catalogs.
var SupportedLocales = []string{"en", "ar"}

type catalog struct {
	messages map[MessageKey]string
}

type embeddedTranslator struct {
	catalogs map[string]catalog
	fallback catalog
}

// NewEmbeddedTranslator loads embedded locale JSON files.
func NewEmbeddedTranslator() (Translator, error) {
	t := &embeddedTranslator{
		catalogs: make(map[string]catalog, len(SupportedLocales)),
	}

	for _, loc := range SupportedLocales {
		data, err := localeFS.ReadFile("locales/" + loc + ".json")
		if err != nil {
			return nil, fmt.Errorf("read locale %s: %w", loc, err)
		}
		var raw map[string]string
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("parse locale %s: %w", loc, err)
		}
		msgs := make(map[MessageKey]string, len(raw))
		for k, v := range raw {
			msgs[MessageKey(k)] = v
		}
		c := catalog{messages: msgs}
		t.catalogs[loc] = c
		if loc == DefaultLocale {
			t.fallback = c
		}
	}

	if len(t.fallback.messages) == 0 {
		return nil, fmt.Errorf("missing fallback locale %q", DefaultLocale)
	}

	return t, nil
}

const DefaultLocale = "en"

// T returns the translated string for key in locale, falling back to English.
// Optional params supply template variables (e.g. {{.Entity}}, {{.ID}}).
func (t *embeddedTranslator) T(locale string, key MessageKey, params ...map[string]string) string {
	if key == "" {
		return ""
	}

	msg := t.lookup(locale, key)
	if msg == "" {
		msg = t.lookup(DefaultLocale, key)
	}
	if msg == "" {
		return string(key)
	}

	if len(params) == 0 || params[0] == nil {
		return msg
	}

	resolved := localizeParams(t, locale, params[0])

	tmpl, err := template.New("msg").Parse(msg)
	if err != nil {
		return msg
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, resolved); err != nil {
		return msg
	}
	return buf.String()
}

// localizeParams translates known param values (e.g. Entity labels) for the locale.
func localizeParams(t *embeddedTranslator, locale string, params map[string]string) map[string]string {
	resolved := make(map[string]string, len(params))
	for k, v := range params {
		resolved[k] = v
	}
	if entity, ok := params["Entity"]; ok {
		resolved["Entity"] = t.entityLabel(locale, entity)
	}
	if typ, ok := params["Type"]; ok {
		resolved["Type"] = t.entityLabel(locale, typ)
	}
	return resolved
}

func (t *embeddedTranslator) entityLabel(locale, name string) string {
	if name == "" {
		return name
	}
	key := entityMessageKey(name)
	if label := t.lookup(locale, key); label != "" {
		return label
	}
	if label := t.lookup(DefaultLocale, key); label != "" {
		return label
	}
	return name
}

func entityMessageKey(name string) MessageKey {
	normalized := strings.ToLower(strings.TrimSpace(name))
	normalized = strings.ReplaceAll(normalized, " ", "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	return MessageKey("entity." + normalized)
}

func (t *embeddedTranslator) lookup(locale string, key MessageKey) string {
	base := normalizeLocale(locale)
	if c, ok := t.catalogs[base]; ok {
		if msg, ok := c.messages[key]; ok {
			return msg
		}
	}
	return ""
}

func normalizeLocale(locale string) string {
	locale = strings.TrimSpace(locale)
	if locale == "" {
		return DefaultLocale
	}
	locale = strings.ToLower(locale)
	if idx := strings.IndexAny(locale, "-_"); idx >= 0 {
		locale = locale[:idx]
	}
	return locale
}
