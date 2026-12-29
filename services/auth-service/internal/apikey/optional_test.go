package apikey

import (
	"encoding/json"
	"testing"
)

func TestOptionalInt(t *testing.T) {
	thirty := 30
	for _, tc := range []struct {
		body    string
		set     bool
		value   *int
		wantErr bool
	}{
		{body: `{}`},
		{body: `{"v":null}`, set: true},
		{body: `{"v":30}`, set: true, value: &thirty},
		{body: `{"v":"30"}`, wantErr: true},
		{body: `{"v":1.5}`, wantErr: true},
	} {
		var got struct {
			V OptionalInt `json:"v"`
		}
		err := json.Unmarshal([]byte(tc.body), &got)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: no error", tc.body)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.body, err)
			continue
		}
		if got.V.Set != tc.set || (got.V.Value == nil) != (tc.value == nil) ||
			(tc.value != nil && *got.V.Value != *tc.value) {
			t.Errorf("%s: got %+v", tc.body, got.V)
		}
	}
}
