package normalization

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func (f resolveFixture) serve(recipeID, rowID, canonicalID uuid.UUID) *httptest.ResponseRecorder {
	l, _ := test.NewNullLogger()
	router := mux.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenant, _ := tenantctx.FromContext(f.ctx)
			// Derived from the request context, which holds the route variables.
			next.ServeHTTP(w, r.WithContext(tenantctx.WithContext(r.Context(), tenant)))
		})
	})
	InitializeRoutes(f.db)(l, server.GetServerInformation(), router)

	body := `{"data":{"type":"ingredient-resolutions","attributes":{"canonicalIngredientId":"` + canonicalID.String() + `"}}}`
	path := "/recipes/" + recipeID.String() + "/ingredients/" + rowID.String() + "/resolve"
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/vnd.api+json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestResolveHandler(t *testing.T) {
	f := newResolveFixture(t)
	cases := []struct {
		name                         string
		recipeID, rowID, canonicalID uuid.UUID
		status                       int
	}{
		{"row of a different recipe", uuid.New(), f.rowID, f.canonical, http.StatusNotFound},
		{"another tenant's canonical ingredient", f.recipeID, f.rowID, f.foreign, http.StatusNotFound},
		{"unknown canonical ingredient", f.recipeID, f.rowID, uuid.New(), http.StatusNotFound},
		{"valid pair", f.recipeID, f.rowID, f.canonical, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.serve(tc.recipeID, tc.rowID, tc.canonicalID)
			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d, body = %s", rec.Code, tc.status, rec.Body.String())
			}
		})
	}
}
