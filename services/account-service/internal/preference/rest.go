package preference

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type RestModel struct {
	Id        uuid.UUID `json:"-"`
	Theme     string    `json:"theme"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (r RestModel) GetName() string { return "preferences" }
func (r RestModel) GetID() string   { return r.Id.String() }
func (r *RestModel) SetID(id string) error {
	var err error
	r.Id, err = uuid.Parse(id)
	return err
}

func Transform(m Model) (RestModel, error) {
	return RestModel{Id: m.Id(), Theme: m.Theme(), CreatedAt: m.CreatedAt(), UpdatedAt: m.UpdatedAt()}, nil
}

func TransformSlice(models []Model) ([]RestModel, error) {
	result := make([]RestModel, len(models))
	for i, m := range models {
		rm, err := Transform(m)
		if err != nil {
			return nil, err
		}
		result[i] = rm
	}
	return result, nil
}

type UpdateRequest struct {
	Id                uuid.UUID  `json:"-"`
	Theme             *string    `json:"theme,omitempty"`
	ActiveHouseholdId *uuid.UUID `json:"active_household_id,omitempty"`
}

func (r UpdateRequest) GetName() string { return "preferences" }
func (r UpdateRequest) GetID() string   { return r.Id.String() }
func (r *UpdateRequest) SetID(id string) error {
	var err error
	r.Id, err = uuid.Parse(id)
	return err
}

// SetToOneReferenceID reads the `activeHousehold` to-one relationship, the
// alternative to the active_household_id attribute. An empty ID is not a request
// to clear the household, so it leaves the field as it was.
func (r *UpdateRequest) SetToOneReferenceID(name, ID string) error {
	if name != "activeHousehold" || ID == "" {
		return nil
	}
	id, err := uuid.Parse(ID)
	if err != nil {
		return err
	}
	if r.ActiveHouseholdId != nil && *r.ActiveHouseholdId != id {
		return errors.New("activeHousehold relationship and active_household_id attribute differ")
	}
	r.ActiveHouseholdId = &id
	return nil
}
