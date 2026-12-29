package access

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

// InitializeInternalRoutes mounts the membership check other services call. It
// guards its one route itself, because other internal routes share the
// /internal prefix.
func InitializeInternalRoutes(db *gorm.DB, token string) func(l logrus.FieldLogger, router *mux.Router) {
	return func(l logrus.FieldLogger, router *mux.Router) {
		router.Handle(sharedauth.MembershipCheckPath,
			sharedauth.RequireInternalToken(token)(checkHandler(NewChecker(db), l)),
		).Methods(http.MethodGet)
	}
}

// checkHandler answers 200 for both outcomes, so a denial cannot be mistaken
// for a routing or deployment fault.
func checkHandler(c *Checker, l logrus.FieldLogger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, tenantID, householdID, err := parseCheckQuery(r.URL.Query())
		if err != nil {
			server.WriteError(w, http.StatusBadRequest, "Bad Request", err.Error())
			return
		}

		access, err := c.Check(r.Context(), userID, tenantID, householdID)
		if err != nil {
			l.WithError(err).Error("membership check failed")
			server.WriteError(w, http.StatusInternalServerError, "Error", "")
			return
		}

		body := sharedauth.CheckResponse{Allowed: access.Allowed, TenantID: access.TenantID, Role: access.Role}
		if access.HouseholdID != uuid.Nil {
			body.HouseholdID = &access.HouseholdID
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(body); err != nil {
			l.WithError(err).Warn("failed to write membership check response")
		}
	})
}

// parseCheckQuery requires user_id and at least one of tenant_id and
// household_id. An absent or empty ID is uuid.Nil.
func parseCheckQuery(q url.Values) (userID, tenantID, householdID uuid.UUID, err error) {
	if userID, err = parseID(q, "user_id"); err != nil {
		return
	}
	if userID == uuid.Nil {
		err = errors.New("user_id is required")
		return
	}
	if tenantID, err = parseID(q, "tenant_id"); err != nil {
		return
	}
	if householdID, err = parseID(q, "household_id"); err != nil {
		return
	}
	if tenantID == uuid.Nil && householdID == uuid.Nil {
		err = errors.New("tenant_id or household_id is required")
	}
	return
}

// parseID rejects a malformed or all-zero value rather than treating it as
// absent, which would drop a constraint the caller asked for.
func parseID(q url.Values, name string) (uuid.UUID, error) {
	raw := q.Get(name)
	if raw == "" {
		return uuid.Nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errors.New(name + " is not a valid ID")
	}
	return id, nil
}
