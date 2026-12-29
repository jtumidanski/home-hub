package ingredient

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/jtumidanski/api2go/jsonapi"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/recipe-service/internal/categoryclient"
	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func InitializeRoutes(db *gorm.DB, catClient *categoryclient.Client) func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
	return func(l logrus.FieldLogger, si jsonapi.ServerInformation, api *mux.Router) {
		rh := server.RegisterHandler(l)(si)
		rihCreate := server.RegisterInputHandler[CreateRequest](l)(si)
		rihUpdate := server.RegisterInputHandler[UpdateRequest](l)(si)
		rihAlias := server.RegisterInputHandler[AddAliasRequest](l)(si)
		rihReassign := server.RegisterInputHandler[ReassignRequest](l)(si)
		rihBulk := server.RegisterInputHandler[BulkCategorizeRequest](l)(si)

		api.HandleFunc("/ingredients", rh("ListIngredients", listIngredientsHandler(db))).Methods(http.MethodGet)
		api.HandleFunc("/ingredients/lookup", rh("LookupIngredient", lookupIngredientHandler(db))).Methods(http.MethodGet)
		api.HandleFunc("/ingredients/category-summary", rh("CategorySummary", categorySummaryHandler(db, catClient))).Methods(http.MethodGet)
		api.HandleFunc("/ingredients/bulk-categorize", rihBulk("BulkCategorize", bulkCategorizeHandler(db))).Methods(http.MethodPost)
		api.HandleFunc("/ingredients", rihCreate("CreateIngredient", createIngredientHandler(db))).Methods(http.MethodPost)
		api.HandleFunc("/ingredients/{id}", rh("GetIngredient", getIngredientHandler(db))).Methods(http.MethodGet)
		api.HandleFunc("/ingredients/{id}", rihUpdate("UpdateIngredient", updateIngredientHandler(db))).Methods(http.MethodPatch)
		api.HandleFunc("/ingredients/{id}", rh("DeleteIngredient", deleteIngredientHandler(db))).Methods(http.MethodDelete)
		api.HandleFunc("/ingredients/{id}/aliases", rihAlias("AddAlias", addAliasHandler(db))).Methods(http.MethodPost)
		api.HandleFunc("/ingredients/{id}/aliases/{aliasId}", rh("RemoveAlias", removeAliasHandler(db))).Methods(http.MethodDelete)
		api.HandleFunc("/ingredients/{id}/recipes", rh("IngredientRecipes", ingredientRecipesHandler(db))).Methods(http.MethodGet)
		api.HandleFunc("/ingredients/{id}/reassign", rihReassign("ReassignIngredient", reassignHandler(db))).Methods(http.MethodPost)
	}
}

func listIngredientsHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			t := tenantctx.MustFromContext(r.Context())
			query := r.URL.Query().Get("search")
			categoryFilter := r.URL.Query().Get("filter[category_id]")
			page := queryInt(r, "page[number]", 1)
			pageSize := queryInt(r, "page[size]", 20)

			proc := NewProcessor(d.Logger(), r.Context(), db)
			models, total, err := proc.SearchWithUsage(t.Id(), query, categoryFilter, page, pageSize)
			if err != nil {
				d.Logger().WithError(err).Error("Failed to list ingredients")
				server.WriteError(w, http.StatusInternalServerError, "Error", "")
				return
			}

			rest := TransformSlice(models)

			items := make([]jsonapi.MarshalIdentifier, len(rest))
			for i := range rest {
				items[i] = &rest[i]
			}
			result, err := jsonapi.MarshalWithURLs(items, c.ServerInformation())
			if err != nil {
				d.Logger().WithError(err).Error("Failed to marshal response")
				server.WriteError(w, http.StatusInternalServerError, "Error", "")
				return
			}

			var resp map[string]interface{}
			if err := json.Unmarshal(result, &resp); err != nil {
				d.Logger().WithError(err).Error("Failed to unmarshal response")
				server.WriteError(w, http.StatusInternalServerError, "Error", "")
				return
			}
			resp["meta"] = map[string]interface{}{
				"total":    total,
				"page":     page,
				"pageSize": pageSize,
			}

			w.Header().Set("Content-Type", "application/vnd.api+json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(resp)
		}
	}
}

func createIngredientHandler(db *gorm.DB) server.InputHandler[CreateRequest] {
	return func(d *server.HandlerDependency, c *server.HandlerContext, input CreateRequest) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			t := tenantctx.MustFromContext(r.Context())

			var categoryID *uuid.UUID
			if input.CategoryId != nil && *input.CategoryId != "" {
				cid, err := uuid.Parse(*input.CategoryId)
				if err != nil {
					server.WriteError(w, http.StatusUnprocessableEntity, "Validation Failed", "categoryId must be a valid UUID")
					return
				}
				categoryID = &cid
			}

			proc := NewProcessor(d.Logger(), r.Context(), db)
			m, err := proc.Create(t.Id(), input.Name, input.DisplayName, input.UnitFamily, categoryID)
			if err != nil {
				if errors.Is(err, ErrNameRequired) {
					server.WriteError(w, http.StatusBadRequest, "Validation Failed", err.Error())
					return
				}
				if errors.Is(err, ErrInvalidUnitFamily) {
					server.WriteError(w, http.StatusUnprocessableEntity, "Validation Failed", err.Error())
					return
				}
				d.Logger().WithError(err).Error("Failed to create ingredient")
				server.WriteError(w, http.StatusInternalServerError, "Create Failed", "")
				return
			}

			rest := TransformDetail(m)
			server.MarshalCreatedResponse[RestDetailModel](d.Logger())(w)(c.ServerInformation())(rest)
		}
	}
}

func getIngredientHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				proc := NewProcessor(d.Logger(), r.Context(), db)
				m, err := proc.Get(id)
				if err != nil {
					writeIngredientError(d.Logger(), w, err, "Failed to get ingredient", "Error")
					return
				}
				rest := TransformDetail(m)
				server.MarshalResponse[RestDetailModel](d.Logger())(w)(c.ServerInformation())(map[string][]string{})(rest)
			}
		})
	}
}

func updateIngredientHandler(db *gorm.DB) server.InputHandler[UpdateRequest] {
	return func(d *server.HandlerDependency, c *server.HandlerContext, input UpdateRequest) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				var name, displayName, unitFamily *string
				if input.Name != "" {
					name = &input.Name
				}
				if input.DisplayName != "" {
					displayName = &input.DisplayName
				}
				if input.UnitFamily != "" {
					unitFamily = &input.UnitFamily
				}

				var categoryOpt *UpdateCategoryOpt
				if input.CategoryId != nil {
					opt := UpdateCategoryOpt{Set: true}
					if *input.CategoryId != "" {
						cid, err := uuid.Parse(*input.CategoryId)
						if err != nil {
							server.WriteError(w, http.StatusUnprocessableEntity, "Validation Failed", "categoryId must be a valid UUID")
							return
						}
						opt.Value = &cid
					}
					categoryOpt = &opt
				}

				proc := NewProcessor(d.Logger(), r.Context(), db)
				m, err := proc.Update(id, name, displayName, unitFamily, categoryOpt)
				if err != nil {
					if errors.Is(err, ErrNotFound) {
						server.WriteError(w, http.StatusNotFound, "Not Found", "Ingredient not found")
						return
					}
					if errors.Is(err, ErrInvalidUnitFamily) {
						server.WriteError(w, http.StatusUnprocessableEntity, "Validation Failed", err.Error())
						return
					}
					d.Logger().WithError(err).Error("Failed to update ingredient")
					server.WriteError(w, http.StatusInternalServerError, "Update Failed", "")
					return
				}

				rest := TransformDetail(m)
				server.MarshalResponse[RestDetailModel](d.Logger())(w)(c.ServerInformation())(map[string][]string{})(rest)
			}
		})
	}
}

func deleteIngredientHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				proc := NewProcessor(d.Logger(), r.Context(), db)
				if err := proc.Delete(id); err != nil {
					writeIngredientError(d.Logger(), w, err, "Failed to delete ingredient", "Delete Failed")
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}
		})
	}
}

func addAliasHandler(db *gorm.DB) server.InputHandler[AddAliasRequest] {
	return func(d *server.HandlerDependency, c *server.HandlerContext, input AddAliasRequest) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				t := tenantctx.MustFromContext(r.Context())
				proc := NewProcessor(d.Logger(), r.Context(), db)
				_, err := proc.AddAlias(t.Id(), id, input.Name)
				if err != nil {
					if errors.Is(err, ErrAliasConflict) {
						server.WriteError(w, http.StatusConflict, "Conflict", err.Error())
						return
					}
					writeIngredientError(d.Logger(), w, err, "Failed to add alias", "Error")
					return
				}

				// Return updated ingredient
				m, err := proc.Get(id)
				if err != nil {
					server.WriteError(w, http.StatusInternalServerError, "Error", "")
					return
				}
				rest := TransformDetail(m)
				server.MarshalCreatedResponse[RestDetailModel](d.Logger())(w)(c.ServerInformation())(rest)
			}
		})
	}
}

func removeAliasHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				aliasIDStr := mux.Vars(r)["aliasId"]
				aliasID, err := uuid.Parse(aliasIDStr)
				if err != nil {
					server.WriteError(w, http.StatusBadRequest, "Invalid Request", "aliasId must be a valid UUID")
					return
				}

				proc := NewProcessor(d.Logger(), r.Context(), db)
				if err := proc.RemoveAlias(id, aliasID); err != nil {
					if errors.Is(err, ErrNotFound) {
						server.WriteError(w, http.StatusNotFound, "Not Found", "Alias not found")
						return
					}
					d.Logger().WithError(err).Error("Failed to remove alias")
					server.WriteError(w, http.StatusInternalServerError, "Error", "")
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}
		})
	}
}

func ingredientRecipesHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				page := queryInt(r, "page[number]", 1)
				pageSize := queryInt(r, "page[size]", 20)

				proc := NewProcessor(d.Logger(), r.Context(), db)
				refs, total, err := proc.GetIngredientRecipes(id, page, pageSize)
				if err != nil {
					d.Logger().WithError(err).Error("Failed to get ingredient recipes")
					server.WriteError(w, http.StatusInternalServerError, "Error", "")
					return
				}

				w.Header().Set("Content-Type", "application/vnd.api+json")
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"data": refs,
					"meta": map[string]interface{}{
						"total":    total,
						"page":     page,
						"pageSize": pageSize,
					},
				})
			}
		})
	}
}

func reassignHandler(db *gorm.DB) server.InputHandler[ReassignRequest] {
	return func(d *server.HandlerDependency, c *server.HandlerContext, input ReassignRequest) http.HandlerFunc {
		return server.ParseID("id", func(id uuid.UUID) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				targetID, err := uuid.Parse(input.TargetIngredientId)
				if err != nil {
					server.WriteError(w, http.StatusBadRequest, "Invalid Request", "targetIngredientId must be a valid UUID")
					return
				}

				t := tenantctx.MustFromContext(r.Context())
				proc := NewProcessor(d.Logger(), r.Context(), db)
				reassigned, err := proc.Merge(t.Id(), id, targetID)
				if err != nil {
					if errors.Is(err, ErrSameIngredient) {
						server.WriteError(w, http.StatusBadRequest, "Invalid Request", err.Error())
						return
					}
					writeIngredientError(d.Logger(), w, err, "Failed to reassign", "Error")
					return
				}

				w.Header().Set("Content-Type", "application/vnd.api+json")
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"meta": map[string]interface{}{
						"reassigned": reassigned,
					},
				})
			}
		})
	}
}

func lookupIngredientHandler(db *gorm.DB) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			t := tenantctx.MustFromContext(r.Context())
			name := r.URL.Query().Get("name")
			if name == "" {
				server.WriteError(w, http.StatusBadRequest, "Invalid Request", "name query parameter is required")
				return
			}

			proc := NewProcessor(d.Logger(), r.Context(), db)
			m, matched, err := proc.LookupByName(t.Id(), name)
			if err != nil {
				d.Logger().WithError(err).Error("Failed to look up ingredient")
				server.WriteError(w, http.StatusInternalServerError, "Error", "")
				return
			}
			if !matched {
				server.WriteError(w, http.StatusNotFound, "Not Found", "Ingredient not found")
				return
			}

			rest := TransformLookup(m)
			server.MarshalResponse[RestLookupModel](d.Logger())(w)(c.ServerInformation())(map[string][]string{})(rest)
		}
	}
}

func bulkCategorizeHandler(db *gorm.DB) server.InputHandler[BulkCategorizeRequest] {
	return func(d *server.HandlerDependency, c *server.HandlerContext, input BulkCategorizeRequest) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			t := tenantctx.MustFromContext(r.Context())

			if len(input.IngredientIds) == 0 {
				server.WriteError(w, http.StatusUnprocessableEntity, "Validation Failed", "ingredient_ids must not be empty")
				return
			}
			if len(input.IngredientIds) > 200 {
				server.WriteError(w, http.StatusUnprocessableEntity, "Validation Failed", "ingredient_ids must not exceed 200 items")
				return
			}

			categoryID, err := uuid.Parse(input.CategoryId)
			if err != nil {
				server.WriteError(w, http.StatusUnprocessableEntity, "Validation Failed", "category_id must be a valid UUID")
				return
			}

			ingredientIDs := make([]uuid.UUID, len(input.IngredientIds))
			for i, idStr := range input.IngredientIds {
				parsed, err := uuid.Parse(idStr)
				if err != nil {
					server.WriteError(w, http.StatusUnprocessableEntity, "Validation Failed", "all ingredient_ids must be valid UUIDs")
					return
				}
				ingredientIDs[i] = parsed
			}

			proc := NewProcessor(d.Logger(), r.Context(), db)
			if err := proc.BulkCategorize(t.Id(), ingredientIDs, categoryID); err != nil {
				d.Logger().WithError(err).Error("Failed to bulk categorize ingredients")
				server.WriteError(w, http.StatusInternalServerError, "Error", "")
				return
			}

			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func categorySummaryHandler(db *gorm.DB, catClient *categoryclient.Client) server.GetHandler {
	return func(d *server.HandlerDependency, c *server.HandlerContext) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			t := tenantctx.MustFromContext(r.Context())

			token := accessTokenCookie(r)
			categories, err := catClient.ListCategories(token, t.Id(), t.HouseholdId())
			if err != nil {
				d.Logger().WithError(err).Error("Failed to fetch categories from category-service")
				server.WriteError(w, http.StatusBadGateway, "Error", "Failed to fetch categories")
				return
			}

			proc := NewProcessor(d.Logger(), r.Context(), db)
			counts, err := proc.CountByCategory(t.Id())
			if err != nil {
				d.Logger().WithError(err).Error("Failed to query ingredient counts by category")
				server.WriteError(w, http.StatusInternalServerError, "Error", "Failed to query ingredient counts")
				return
			}

			rest := make([]RestCategorySummary, len(categories))
			for i, cat := range categories {
				rest[i] = RestCategorySummary{
					Id:              cat.ID,
					Name:            cat.Name,
					SortOrder:       cat.SortOrder,
					IngredientCount: counts[cat.ID],
					CreatedAt:       cat.CreatedAt,
					UpdatedAt:       cat.UpdatedAt,
				}
			}

			server.MarshalSliceResponse[RestCategorySummary](d.Logger())(w)(c.ServerInformation())(rest)
		}
	}
}

// writeIngredientError answers 404 for an ingredient the tenant does not have
// and logs anything else as a 500.
func writeIngredientError(l logrus.FieldLogger, w http.ResponseWriter, err error, logMessage, title string) {
	if errors.Is(err, ErrNotFound) {
		server.WriteError(w, http.StatusNotFound, "Not Found", "Ingredient not found")
		return
	}
	l.WithError(err).Error(logMessage)
	server.WriteError(w, http.StatusInternalServerError, title, "")
}

func accessTokenCookie(r *http.Request) string {
	if c, err := r.Cookie("access_token"); err == nil {
		return c.Value
	}
	return ""
}

func queryInt(r *http.Request, key string, defaultVal int) int {
	s := r.URL.Query().Get(key)
	if s == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 {
		return defaultVal
	}
	return v
}
