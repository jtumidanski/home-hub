package apikey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/auth-service/internal/user"
	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/model"
)

const (
	keyPrefix         = "hh_"
	keyBytes          = 32
	displayPrefixLen  = len(keyPrefix) + 8
	maxActiveKeys     = 20
	defaultExpiryDays = 90
)

var (
	expiryDays = []int{30, 90, 365}
	keyFormat  = regexp.MustCompile(`^hh_[0-9a-f]{64}$`)

	ErrInvalidExpiry         = errors.New("expiry must be 30, 90 or 365 days, or never")
	ErrNotMember             = errors.New("not a member of the household")
	ErrKeyLimit              = errors.New("active API key limit reached")
	ErrNotFound              = errors.New("api key not found")
	ErrMembershipUnavailable = errors.New("membership could not be checked")
)

// CreateAttrs are the caller-supplied attributes of a new key.
type CreateAttrs struct {
	Name          string
	HouseholdID   uuid.UUID
	AccessLevel   string
	ExpiresInDays *int // nil means the key never expires
}

type Processor struct {
	l   logrus.FieldLogger
	ctx context.Context
	db  *gorm.DB
	mc  auth.MembershipChecker
}

func NewProcessor(l logrus.FieldLogger, ctx context.Context, db *gorm.DB, mc auth.MembershipChecker) *Processor {
	return &Processor{l: l, ctx: ctx, db: db, mc: mc}
}

// Create stores a new key for a household the user belongs to. The raw key is
// returned here and nowhere else.
func (p *Processor) Create(userID uuid.UUID, a CreateAttrs) (Model, string, error) {
	name := strings.TrimSpace(a.Name)
	if err := validateName(name); err != nil {
		return Model{}, "", err
	}
	if err := validateAccessLevel(a.AccessLevel); err != nil {
		return Model{}, "", err
	}
	if a.ExpiresInDays != nil && !slices.Contains(expiryDays, *a.ExpiresInDays) {
		return Model{}, "", ErrInvalidExpiry
	}

	// The check is an HTTP call, so it happens before the transaction.
	tenantID, err := p.tenantOf(userID, a.HouseholdID)
	if err != nil {
		return Model{}, "", err
	}

	raw, err := generateKey()
	if err != nil {
		return Model{}, "", err
	}

	now := time.Now().UTC()
	var expiresAt *time.Time
	if a.ExpiresInDays != nil {
		t := now.Add(time.Duration(*a.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &t
	}
	m, err := NewBuilder().
		SetId(uuid.New()).
		SetTenantId(tenantID).
		SetHouseholdId(a.HouseholdID).
		SetUserId(userID).
		SetName(name).
		SetKeyHash(hashKey(raw)).
		SetKeyPrefix(raw[:displayPrefixLen]).
		SetAccessLevel(a.AccessLevel).
		SetExpiresAt(expiresAt).
		SetCreatedAt(now).
		SetUpdatedAt(now).
		Build()
	if err != nil {
		return Model{}, "", err
	}

	var e Entity
	err = p.db.WithContext(p.ctx).Transaction(func(tx *gorm.DB) error {
		// The user row lock keeps concurrent requests from all passing the count.
		if _, err := user.NewProcessor(p.l, p.ctx, tx).LockByID(userID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotMember
			}
			return err
		}
		n, err := countActive(tx, userID, now)
		if err != nil {
			return err
		}
		if n >= maxActiveKeys {
			return ErrKeyLimit
		}
		e, err = create(tx, m)
		return err
	})
	if err != nil {
		return Model{}, "", err
	}

	m, err = Make(e)
	if err != nil {
		return Model{}, "", err
	}
	return m, raw, nil
}

// tenantOf returns the tenant of a household the user is a member of.
func (p *Processor) tenantOf(userID, householdID uuid.UUID) (uuid.UUID, error) {
	// The checker must not be given two nil IDs.
	if householdID == uuid.Nil {
		return uuid.Nil, ErrNotMember
	}
	access, err := p.mc.Check(p.ctx, userID, uuid.Nil, householdID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: %w", ErrMembershipUnavailable, err)
	}
	if !access.Allowed {
		return uuid.Nil, ErrNotMember
	}
	if access.TenantID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("%w: answer names no tenant", ErrMembershipUnavailable)
	}
	return access.TenantID, nil
}

// ListByUser returns all of the user's keys, newest first, including expired and
// revoked ones.
func (p *Processor) ListByUser(userID uuid.UUID) ([]Model, error) {
	return model.SliceMap(Make)(getByUser(userID)(p.db.WithContext(p.ctx)))()
}

// Revoke revokes the user's key. Revoking a revoked key succeeds and changes
// nothing.
func (p *Processor) Revoke(id, userID uuid.UUID) error {
	db := p.db.WithContext(p.ctx)
	changed, err := revoke(db, id, userID, time.Now().UTC())
	if err != nil || changed {
		return err
	}
	if _, err := getByIDAndUser(id, userID)(db)(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

func generateKey() (string, error) {
	b := make([]byte, keyBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return keyPrefix + hex.EncodeToString(b), nil
}

// hashKey is unsalted SHA-256: the key has 256 bits of entropy.
func hashKey(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func validFormat(raw string) bool {
	return keyFormat.MatchString(raw)
}
