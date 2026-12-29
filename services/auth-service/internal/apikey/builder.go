package apikey

import (
	"errors"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jtumidanski/home-hub/shared/go/auth"
)

const maxNameLength = 100

var (
	ErrTenantIDRequired    = errors.New("api key tenant ID is required")
	ErrHouseholdIDRequired = errors.New("api key household ID is required")
	ErrUserIDRequired      = errors.New("api key user ID is required")
	ErrKeyHashRequired     = errors.New("api key hash is required")
	ErrKeyPrefixRequired   = errors.New("api key prefix is required")
	ErrInvalidName         = errors.New("name must be 1 to 100 characters")
	ErrInvalidAccessLevel  = errors.New("access level must be read or read_write")
)

type Builder struct {
	m Model
}

func NewBuilder() *Builder {
	return &Builder{}
}

func (b *Builder) SetId(id uuid.UUID) *Builder          { b.m.id = id; return b }
func (b *Builder) SetTenantId(id uuid.UUID) *Builder    { b.m.tenantId = id; return b }
func (b *Builder) SetHouseholdId(id uuid.UUID) *Builder { b.m.householdId = id; return b }
func (b *Builder) SetUserId(id uuid.UUID) *Builder      { b.m.userId = id; return b }
func (b *Builder) SetName(name string) *Builder         { b.m.name = name; return b }
func (b *Builder) SetKeyHash(hash string) *Builder      { b.m.keyHash = hash; return b }
func (b *Builder) SetKeyPrefix(prefix string) *Builder  { b.m.keyPrefix = prefix; return b }
func (b *Builder) SetAccessLevel(level string) *Builder { b.m.accessLevel = level; return b }
func (b *Builder) SetExpiresAt(t *time.Time) *Builder   { b.m.expiresAt = t; return b }
func (b *Builder) SetLastUsedAt(t *time.Time) *Builder  { b.m.lastUsedAt = t; return b }
func (b *Builder) SetRevokedAt(t *time.Time) *Builder   { b.m.revokedAt = t; return b }
func (b *Builder) SetCreatedAt(t time.Time) *Builder    { b.m.createdAt = t; return b }
func (b *Builder) SetUpdatedAt(t time.Time) *Builder    { b.m.updatedAt = t; return b }

func (b *Builder) Build() (Model, error) {
	if b.m.tenantId == uuid.Nil {
		return Model{}, ErrTenantIDRequired
	}
	if b.m.householdId == uuid.Nil {
		return Model{}, ErrHouseholdIDRequired
	}
	if b.m.userId == uuid.Nil {
		return Model{}, ErrUserIDRequired
	}
	if err := validateName(b.m.name); err != nil {
		return Model{}, err
	}
	if b.m.keyHash == "" {
		return Model{}, ErrKeyHashRequired
	}
	if b.m.keyPrefix == "" {
		return Model{}, ErrKeyPrefixRequired
	}
	if err := validateAccessLevel(b.m.accessLevel); err != nil {
		return Model{}, err
	}
	return b.m, nil
}

// validateName expects an already trimmed name. Length is counted in runes.
func validateName(name string) error {
	if n := utf8.RuneCountInString(name); n == 0 || n > maxNameLength {
		return ErrInvalidName
	}
	return nil
}

func validateAccessLevel(level string) error {
	if level != auth.AccessRead && level != auth.AccessReadWrite {
		return ErrInvalidAccessLevel
	}
	return nil
}
