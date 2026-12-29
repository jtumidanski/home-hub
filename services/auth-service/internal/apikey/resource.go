package apikey

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/jtumidanski/api2go/jsonapi"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	authjwt "github.com/jtumidanski/home-hub/services/auth-service/internal/jwt"
	"github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
)

// InitializeRoutes registers API key routes. They are for browser sessions only.
func InitializeRoutes(db *gorm.DB, issuer *authjwt.Issuer, mc auth.MembershipChecker) func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
	return func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
		rh := server.RegisterHandler(l)(si)
		rih := server.RegisterInputHandler[CreateRequest](l)(si)
		api.HandleFunc("/auth/api-keys", rh("ListApiKeys", listHandler(db, issuer, mc))).Methods(http.MethodGet)
		api.HandleFunc("/auth/api-keys", rih("CreateApiKey", createHandler(db, issuer, mc))).Methods(http.MethodPost)
		api.HandleFunc("/auth/api-keys/{id}", rh("RevokeApiKey", revokeHandler(db, issuer, mc))).Methods(http.MethodDelete)
	}
}

// authenticate returns the browser session's user, or writes the error response.
func authenticate(w http.ResponseWriter, r *http.Request, issuer *authjwt.Issuer) (uuid.UUID, bool) {
	claims, err := authjwt.ExtractClaimsFromCookie(r, issuer.PublicKey())
	if errors.Is(err, authjwt.ErrAgentToken) {
		server.WriteError(w, http.StatusForbidden, "Forbidden", "Agent tokens cannot manage API keys")
		return uuid.Nil, false
	}
	if err != nil {
		server.WriteError(w, http.StatusUnauthorized, "Unauthorized", "Invalid or missing token")
		return uuid.Nil, false
	}
	return claims.UserID, true
}

func listHandler(db *gorm.DB, issuer *authjwt.Issuer, mc auth.MembershipChecker) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			userID, ok := authenticate(w, r, issuer)
			if !ok {
				return
			}

			models, err := NewProcessor(d.Logger(), r.Context(), db, mc).ListByUser(userID)
			if err != nil {
				d.Logger().WithError(err).Error("Listing API keys")
				server.WriteError(w, http.StatusInternalServerError, "Error", "")
				return
			}

			rest, err := TransformSlice(models)
			if err != nil {
				d.Logger().WithError(err).Error("Creating REST models")
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			server.MarshalSliceResponse[RestModel](d.Logger())(w)(c.ServerInformation())(rest)
		}
	}
}

func createHandler(db *gorm.DB, issuer *authjwt.Issuer, mc auth.MembershipChecker) server.InputHandler[CreateRequest] {
	return func(d *server.HandlerDependency, c *server.HandlerContext, input CreateRequest) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			userID, ok := authenticate(w, r, issuer)
			if !ok {
				return
			}

			m, raw, err := NewProcessor(d.Logger(), r.Context(), db, mc).Create(userID, input.Attrs())
			if err != nil {
				writeCreateError(w, d.Logger(), err)
				return
			}

			rest, err := Transform(m)
			if err != nil {
				d.Logger().WithError(err).Error("Creating REST model")
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			rest.Key = raw
			w.Header().Set("Cache-Control", "no-store")
			server.MarshalCreatedResponse[RestModel](d.Logger())(w)(c.ServerInformation())(rest)
		}
	}
}

func writeCreateError(w http.ResponseWriter, l logrus.FieldLogger, err error) {
	switch {
	case errors.Is(err, ErrInvalidName), errors.Is(err, ErrInvalidAccessLevel), errors.Is(err, ErrInvalidExpiry):
		server.WriteError(w, http.StatusBadRequest, "Invalid Request", err.Error())
	case errors.Is(err, ErrNotMember):
		server.WriteJSONAPIError(w, http.StatusForbidden, "context_forbidden", "Forbidden", "", "")
	case errors.Is(err, ErrKeyLimit):
		server.WriteError(w, http.StatusConflict, "Conflict", err.Error())
	case errors.Is(err, ErrMembershipUnavailable):
		l.WithError(err).Warn("membership check failed")
		server.WriteJSONAPIError(w, http.StatusServiceUnavailable, "membership_unavailable", "Service Unavailable", "", "")
	default:
		l.WithError(err).Error("Creating API key")
		server.WriteError(w, http.StatusInternalServerError, "Error", "")
	}
}

func revokeHandler(db *gorm.DB, issuer *authjwt.Issuer, mc auth.MembershipChecker) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			userID, ok := authenticate(w, r, issuer)
			if !ok {
				return
			}

			server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					err := NewProcessor(d.Logger(), r.Context(), db, mc).Revoke(id, userID)
					if errors.Is(err, ErrNotFound) {
						server.WriteError(w, http.StatusNotFound, "Not Found", "API key not found")
						return
					}
					if err != nil {
						d.Logger().WithError(err).Error("Revoking API key")
						server.WriteError(w, http.StatusInternalServerError, "Error", "")
						return
					}
					w.WriteHeader(http.StatusNoContent)
				}
			})(w, r)
		}
	}
}
