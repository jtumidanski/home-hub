package apikey

import (
	"time"

	"github.com/google/uuid"
)

// Status is the derived state of an API key.
type Status string

const (
	StatusActive  Status = "active"
	StatusExpired Status = "expired"
	StatusRevoked Status = "revoked"
)

// Model is the immutable domain model for an API key. It never holds the raw key.
type Model struct {
	id          uuid.UUID
	tenantId    uuid.UUID
	householdId uuid.UUID
	userId      uuid.UUID
	name        string
	keyHash     string
	keyPrefix   string
	accessLevel string
	expiresAt   *time.Time
	lastUsedAt  *time.Time
	revokedAt   *time.Time
	createdAt   time.Time
	updatedAt   time.Time
}

func (m Model) Id() uuid.UUID          { return m.id }
func (m Model) TenantId() uuid.UUID    { return m.tenantId }
func (m Model) HouseholdId() uuid.UUID { return m.householdId }
func (m Model) UserId() uuid.UUID      { return m.userId }
func (m Model) Name() string           { return m.name }
func (m Model) KeyHash() string        { return m.keyHash }
func (m Model) KeyPrefix() string      { return m.keyPrefix }
func (m Model) AccessLevel() string    { return m.accessLevel }
func (m Model) ExpiresAt() *time.Time  { return m.expiresAt }
func (m Model) LastUsedAt() *time.Time { return m.lastUsedAt }
func (m Model) RevokedAt() *time.Time  { return m.revokedAt }
func (m Model) CreatedAt() time.Time   { return m.createdAt }
func (m Model) UpdatedAt() time.Time   { return m.updatedAt }

// Status reports the key's state at now. Revocation wins over expiry, and a key
// is expired from its expiry instant on.
func (m Model) Status(now time.Time) Status {
	if m.revokedAt != nil {
		return StatusRevoked
	}
	if m.expiresAt != nil && !now.Before(*m.expiresAt) {
		return StatusExpired
	}
	return StatusActive
}

// ToEntity converts the domain model back to a database entity.
func (m Model) ToEntity() Entity {
	return Entity{
		Id:          m.id,
		TenantId:    m.tenantId,
		HouseholdId: m.householdId,
		UserId:      m.userId,
		Name:        m.name,
		KeyHash:     m.keyHash,
		KeyPrefix:   m.keyPrefix,
		AccessLevel: m.accessLevel,
		ExpiresAt:   m.expiresAt,
		LastUsedAt:  m.lastUsedAt,
		RevokedAt:   m.revokedAt,
		CreatedAt:   m.createdAt,
		UpdatedAt:   m.updatedAt,
	}
}
