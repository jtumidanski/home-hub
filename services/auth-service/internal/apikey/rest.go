package apikey

import (
	"time"

	"github.com/google/uuid"
)

const resourceType = "api-keys"

// RestModel is the JSON:API representation of an API key.
type RestModel struct {
	Id          uuid.UUID  `json:"-"`
	Name        string     `json:"name"`
	HouseholdID uuid.UUID  `json:"household_id"`
	AccessLevel string     `json:"access_level"`
	KeyPrefix   string     `json:"key_prefix"`
	Key         string     `json:"key,omitempty"` // set only in the create response
	Status      Status     `json:"status"`
	ExpiresAt   *time.Time `json:"expires_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (r RestModel) GetName() string { return resourceType }
func (r RestModel) GetID() string   { return r.Id.String() }
func (r *RestModel) SetID(id string) error {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	r.Id = parsed
	return nil
}

// Transform converts a domain Model to a RestModel with its status as of now.
func Transform(m Model) (RestModel, error) {
	return RestModel{
		Id:          m.Id(),
		Name:        m.Name(),
		HouseholdID: m.HouseholdId(),
		AccessLevel: m.AccessLevel(),
		KeyPrefix:   m.KeyPrefix(),
		Status:      m.Status(time.Now().UTC()),
		ExpiresAt:   utc(m.ExpiresAt()),
		LastUsedAt:  utc(m.LastUsedAt()),
		RevokedAt:   utc(m.RevokedAt()),
		CreatedAt:   m.CreatedAt().UTC(),
	}, nil
}

// TransformSlice converts a slice of domain Models to RestModels.
func TransformSlice(models []Model) ([]RestModel, error) {
	restModels := make([]RestModel, len(models))
	for i, m := range models {
		rm, err := Transform(m)
		if err != nil {
			return nil, err
		}
		restModels[i] = rm
	}
	return restModels, nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// CreateRequest is the JSON:API request body for POST /auth/api-keys.
type CreateRequest struct {
	Id            uuid.UUID   `json:"-"`
	Name          string      `json:"name"`
	HouseholdID   uuid.UUID   `json:"household_id"`
	AccessLevel   string      `json:"access_level"`
	ExpiresInDays OptionalInt `json:"expires_in_days"`
}

func (r CreateRequest) GetName() string { return resourceType }
func (r CreateRequest) GetID() string   { return r.Id.String() }
func (r *CreateRequest) SetID(id string) error {
	if id == "" {
		return nil
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	r.Id = parsed
	return nil
}

// Attrs converts the request to creation attributes: an omitted expiry takes
// the default, an explicit null means never.
func (r CreateRequest) Attrs() CreateAttrs {
	expiresInDays := r.ExpiresInDays.Value
	if !r.ExpiresInDays.Set {
		days := defaultExpiryDays
		expiresInDays = &days
	}
	return CreateAttrs{
		Name:          r.Name,
		HouseholdID:   r.HouseholdID,
		AccessLevel:   r.AccessLevel,
		ExpiresInDays: expiresInDays,
	}
}
