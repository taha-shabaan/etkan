package localization

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/etkan/server/internal/shared/contracts/unitofwork"
	domainerrors "github.com/etkan/server/internal/shared/domain/errors"
)

// Entity type constants for translatable aggregate roots.
const (
	EntityTypeProduct             = "product"
	EntityTypeCategory            = "category"
	EntityTypeAttributeDefinition = "attribute_definition"
)

// Translatable field constants.
const (
	FieldName            = "name"
	FieldDescription     = "description"
	FieldMetaTitle       = "meta_title"
	FieldMetaDescription = "meta_description"
)

// Translation is a transport-safe translation model used across modules.
type Translation struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	EntityType string
	EntityID   uuid.UUID
	Locale     string
	Field      string
	Value      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// NewTranslation validates and constructs a Translation.
func NewTranslation(id, tenantID uuid.UUID, entityType string, entityID uuid.UUID, locale, field, value string) (*Translation, error) {
	var fields []domainerrors.FieldError
	if entityType == "" {
		fields = append(fields, domainerrors.FieldError{Field: "entity_type", Message: "entity_type is required"})
	}
	if locale == "" {
		fields = append(fields, domainerrors.FieldError{Field: "locale", Message: "locale is required"})
	}
	if field == "" {
		fields = append(fields, domainerrors.FieldError{Field: "field", Message: "field is required"})
	}
	if len(fields) > 0 {
		return nil, domainerrors.NewValidation("invalid translation", fields...)
	}

	return &Translation{
		ID:         id,
		TenantID:   tenantID,
		EntityType: entityType,
		EntityID:   entityID,
		Locale:     locale,
		Field:      field,
		Value:      value,
	}, nil
}

// Repository exposes translation persistence without cross-module imports.
type Repository interface {
	Upsert(ctx context.Context, translation *Translation) error
	BatchUpsert(ctx context.Context, translations []*Translation) error
	GetByEntity(ctx context.Context, tenantID uuid.UUID, entityType string, entityID uuid.UUID, locale string) ([]*Translation, error)
	GetAllByEntity(ctx context.Context, tenantID uuid.UUID, entityType string, entityID uuid.UUID) ([]*Translation, error)
	// GetAllByEntityIDs loads translations for many entities of the same type in one query.
	GetAllByEntityIDs(ctx context.Context, tenantID uuid.UUID, entityType string, entityIDs []uuid.UUID) ([]*Translation, error)
	DeleteByEntity(ctx context.Context, tenantID uuid.UUID, entityType string, entityID uuid.UUID) error
	WithTx(tx unitofwork.Tx) (Repository, error)
}
