package household

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/jtumidanski/api2go/jsonapi"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/account-service/internal/membership"
	sharedauth "github.com/jtumidanski/home-hub/shared/go/auth"
	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func InitializeRoutes(db *gorm.DB) func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
	return func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
		rh := server.RegisterHandler(l)(si)
		rihUpdate := server.RegisterInputHandler[UpdateRequest](l)(si)

		api.HandleFunc("/households", rh("ListHouseholds", listHandler(db))).Methods(http.MethodGet)
		api.HandleFunc("/households/{id}", rh("GetHousehold", getHandler(db))).Methods(http.MethodGet)
		api.HandleFunc("/households/{id}", rihUpdate("UpdateHousehold", updateHandler(db))).Methods(http.MethodPatch)
		api.HandleFunc("/households/{id}/members", rh("ListHouseholdMembers", listMembersHandler(db))).Methods(http.MethodGet)
	}
}

// InitializeIdentityRoutes registers the routes served without a tenant
// context. Creating a household authorizes against the tenant header itself,
// because during onboarding there is no membership yet.
func InitializeIdentityRoutes(db *gorm.DB) func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
	return func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
		rihCreate := server.RegisterInputHandler[CreateRequest](l)(si)

		api.HandleFunc("/households", rihCreate("CreateHousehold", createHandler(db))).Methods(http.MethodPost)
	}
}

func listHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			t := tenantctx.MustFromContext(r.Context())
			proc := NewProcessor(d.Logger(), r.Context(), db)
			models, err := proc.ByUserProvider(t.UserId())()
			if err != nil {
				d.Logger().WithError(err).Error("Failed to list households")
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

func createHandler(db *gorm.DB) server.InputHandler[CreateRequest] {
	return func(d *server.HandlerDependency, c *server.HandlerContext, input CreateRequest) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			t := tenantctx.MustFromContext(r.Context())
			proc := NewProcessor(d.Logger(), r.Context(), db)
			tenantID := sharedauth.RequestedContext(r).TenantID
			m, err := proc.CreateAuthorized(tenantID, t.UserId(), input.Name, input.Timezone, input.Units)
			if err != nil {
				if errors.Is(err, ErrNotAuthorized) {
					d.Logger().WithError(err).Warn("Household creation refused")
					server.WriteError(w, http.StatusForbidden, "Forbidden", err.Error())
					return
				}
				if errors.Is(err, ErrNameRequired) || errors.Is(err, ErrTimezoneRequired) || errors.Is(err, ErrUnitsRequired) {
					d.Logger().WithError(err).Error("Validation failed")
					server.WriteError(w, http.StatusBadRequest, "Validation Failed", err.Error())
					return
				}
				d.Logger().WithError(err).Error("Failed to create household")
				server.WriteError(w, http.StatusInternalServerError, "Create Failed", "")
				return
			}
			rest, err := Transform(m)
			if err != nil {
				d.Logger().WithError(err).Error("Creating REST model")
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			server.MarshalCreatedResponse[RestModel](d.Logger())(w)(c.ServerInformation())(rest)
		}
	}
}

func getHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				t := tenantctx.MustFromContext(r.Context())
				proc := NewProcessor(d.Logger(), r.Context(), db)
				m, err := proc.ByIDAuthorized(t.UserId(), id)
				if err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						d.Logger().WithError(err).Error("Household not found")
						server.WriteError(w, http.StatusNotFound, "Not Found", "")
						return
					}
					d.Logger().WithError(err).Error("Failed to get household")
					server.WriteError(w, http.StatusInternalServerError, "Error", "")
					return
				}
				rest, err := Transform(m)
				if err != nil {
					d.Logger().WithError(err).Error("Creating REST model")
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				server.MarshalResponse[RestModel](d.Logger())(w)(c.ServerInformation())(map[string][]string{})(rest)
			}
		})
	}
}

func listMembersHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				t := tenantctx.MustFromContext(r.Context())
				proc := NewProcessor(d.Logger(), r.Context(), db)
				members, err := proc.MembersByHouseholdAuthorized(t.UserId(), id)
				if err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						server.WriteError(w, http.StatusNotFound, "Not Found", "")
						return
					}
					d.Logger().WithError(err).Error("Failed to list household members")
					server.WriteError(w, http.StatusInternalServerError, "Error", "")
					return
				}
				rest := TransformMembers(members)
				server.MarshalSliceResponse[MemberRestModel](d.Logger())(w)(c.ServerInformation())(rest)
			}
		})
	}
}

func isValidationError(err error) bool {
	return errors.Is(err, ErrNameRequired) || errors.Is(err, ErrTimezoneRequired) || errors.Is(err, ErrUnitsRequired) ||
		errors.Is(err, ErrPartialCoordinates) || errors.Is(err, ErrLatitudeOutOfRange) || errors.Is(err, ErrLongitudeOutOfRange)
}

func updateHandler(db *gorm.DB) server.InputHandler[UpdateRequest] {
	return func(d *server.HandlerDependency, c *server.HandlerContext, input UpdateRequest) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				t := tenantctx.MustFromContext(r.Context())
				proc := NewProcessor(d.Logger(), r.Context(), db)
				m, err := proc.UpdateAuthorized(t.UserId(), id, input.Name, input.Timezone, input.Units, input.Latitude, input.Longitude, input.LocationName)
				if err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						d.Logger().WithError(err).Error("Household not found")
						server.WriteError(w, http.StatusNotFound, "Not Found", "")
						return
					}
					if errors.Is(err, membership.ErrNotAuthorized) {
						server.WriteError(w, http.StatusForbidden, "Forbidden", err.Error())
						return
					}
					if isValidationError(err) {
						d.Logger().WithError(err).Error("Validation failed")
						server.WriteError(w, http.StatusBadRequest, "Validation Failed", err.Error())
						return
					}
					d.Logger().WithError(err).Error("Failed to update household")
					server.WriteError(w, http.StatusInternalServerError, "Update Failed", "")
					return
				}
				rest, err := Transform(m)
				if err != nil {
					d.Logger().WithError(err).Error("Creating REST model")
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				server.MarshalResponse[RestModel](d.Logger())(w)(c.ServerInformation())(map[string][]string{})(rest)
			}
		})
	}
}
