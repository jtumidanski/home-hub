package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/shared/go/auth"
)

func TestRequireInternalToken(t *testing.T) {
	tests := []struct {
		name       string
		configured string
		header     string
		status     int
	}{
		{name: "right", configured: "s3cret", header: "Bearer s3cret", status: 200},
		{name: "wrong", configured: "s3cret", header: "Bearer nope", status: 401},
		{name: "missing", configured: "s3cret", status: 401},
		{name: "no bearer scheme", configured: "s3cret", header: "s3cret", status: 401},
		{name: "unconfigured, empty bearer", header: "Bearer ", status: 401},
		{name: "unconfigured, any bearer", header: "Bearer anything", status: 401},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := auth.RequireInternalToken(tc.configured)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d", rec.Code, tc.status)
			}
		})
	}
}

func TestMustHaveInternalToken(t *testing.T) {
	for _, tc := range []struct {
		token string
		exits []int
	}{
		{token: "", exits: []int{1}},
		{token: "s3cret"},
	} {
		l, _ := logtest.NewNullLogger()
		var exits []int
		l.ExitFunc = func(code int) { exits = append(exits, code) }

		auth.MustHaveInternalToken(l, tc.token)

		if len(exits) != len(tc.exits) || (len(exits) == 1 && exits[0] != tc.exits[0]) {
			t.Errorf("token %q: exits = %v, want %v", tc.token, exits, tc.exits)
		}
	}
}
