package apikey

import "encoding/json"

// OptionalInt is a request attribute for which an absent member, an explicit
// null and a number all mean different things.
type OptionalInt struct {
	Set   bool
	Value *int
}

// UnmarshalJSON is only called for a member that is present, null included.
func (o *OptionalInt) UnmarshalJSON(data []byte) error {
	var v *int
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Set, o.Value = true, v
	return nil
}
