// Package keygen builds canonical object keys shared by storage adapters.
package keygen

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/etkan/server/internal/shared/contracts/storage"
)

var (
	entityTypePattern = regexp.MustCompile(`[^a-z0-9_-]+`)
	unsafeNamePattern = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

// ObjectKey returns tenants/{tenant}/{entityType}/{entityID}/{unique}_{filename}.
func ObjectKey(unique string, p storage.KeyParams) string {
	if strings.TrimSpace(unique) == "" {
		unique = "unknown"
	}
	et := sanitizeEntityType(p.EntityType)
	fn := sanitizeFilename(p.Filename)
	return fmt.Sprintf("tenants/%s/%s/%s/%s_%s", p.TenantID.String(), et, p.EntityID.String(), unique, fn)
}

func sanitizeEntityType(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = entityTypePattern.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "unknown"
	}
	const max = 64
	if len(s) > max {
		return s[:max]
	}
	return s
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	name = unsafeNamePattern.ReplaceAllString(name, "_")
	const max = 180
	if len(name) > max {
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		if len(ext) > 20 {
			ext = ext[:20]
		}
		keep := max - len(ext) - 1
		if keep < 1 || keep > len(base) {
			return "file" + ext
		}
		name = base[:keep] + ext
	}
	return name
}

// ValidateKeyParams returns an error if required fields are missing.
func ValidateKeyParams(p storage.KeyParams) error {
	if p.TenantID == uuid.Nil {
		return fmt.Errorf("storage key: tenant_id is required")
	}
	if p.EntityID == uuid.Nil {
		return fmt.Errorf("storage key: entity_id is required")
	}
	if strings.TrimSpace(p.EntityType) == "" {
		return fmt.Errorf("storage key: entity_type is required")
	}
	if strings.TrimSpace(p.Filename) == "" {
		return fmt.Errorf("storage key: filename is required")
	}
	return nil
}
