package list

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jtumidanski/home-hub/services/shopping-service/internal/item"
	"github.com/jtumidanski/home-hub/shared/go/server"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

type httpFixture struct {
	router *mux.Router
	p      *Processor
	list   Model
	item   item.Model
}

func newHTTPFixture(t *testing.T) httpFixture {
	t.Helper()
	// Recipe-service stub: always 404 so auto-categorization misses.
	rec := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(rec.Close)
	cat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(cat.Close)

	db := setupTestDB(t)
	tenantID, householdID, userID := uuid.New(), uuid.New(), uuid.New()
	tc := tenantctx.New(tenantID, householdID, userID)
	ctx := tenantctx.WithContext(t.Context(), tc)
	l, _ := test.NewNullLogger()

	router := mux.NewRouter()
	api := router.PathPrefix("/api/v1").Subrouter()
	api.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(tenantctx.WithContext(r.Context(), tc)))
		})
	})
	InitializeRoutes(db, cat.URL, rec.URL)(l, server.GetServerInformation(), api)

	p := NewProcessor(l, ctx, db, nil, nil)
	lst := createTestList(t, p, tenantID, householdID, userID, "L")
	qty := "1 cup"
	it, err := item.NewProcessor(l, ctx, db).Add(item.AddInput{ListID: lst.Id(), Name: "red onion", Quantity: &qty})
	require.NoError(t, err)
	return httpFixture{router: router, p: p, list: lst, item: it}
}

func (f httpFixture) do(method, listID, itemID, body string) *httptest.ResponseRecorder {
	path := "/api/v1/shopping/lists/" + listID + "/items/" + itemID + "/substitution"
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/vnd.api+json")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func substBody(name string) string {
	b, _ := json.Marshal(map[string]any{"data": map[string]any{
		"type":       "shopping-item-substitutions",
		"attributes": map[string]any{"name": name},
	}})
	return string(b)
}

type itemDoc struct {
	Data struct {
		Attributes map[string]any `json:"attributes"`
	} `json:"data"`
}

func TestSubstituteItemHandler(t *testing.T) {
	long := strings.Repeat("a", 256)
	tests := []struct {
		name    string
		archive bool
		listID  func(f httpFixture) string
		itemID  func(f httpFixture) string
		body    string
		want    int
	}{
		{"valid", false, nil, nil, substBody("shallots"), 200},
		{"malformed json", false, nil, nil, `{not json`, 400},
		{"unknown list", false, func(httpFixture) string { return uuid.NewString() }, nil, substBody("shallots"), 404},
		{"unknown item", false, nil, func(httpFixture) string { return uuid.NewString() }, substBody("shallots"), 404},
		{"foreign list item", false, nil, func(f httpFixture) string { return f.foreignItemID(t) }, substBody("shallots"), 404},
		{"archived", true, nil, nil, substBody("shallots"), 409},
		{"archived foreign item", true, nil, func(f httpFixture) string { return f.foreignItemID(t) }, substBody("shallots"), 409},
		{"empty name", false, nil, nil, substBody(""), 422},
		{"name too long", false, nil, nil, substBody(long), 422},
		{"same as original", false, nil, nil, substBody(" RED onion "), 422},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newHTTPFixture(t)
			listID, itemID := f.list.Id().String(), f.item.Id().String()
			if tt.itemID != nil {
				itemID = tt.itemID(f)
			}
			if tt.archive {
				_, err := f.p.Archive(f.list.Id())
				require.NoError(t, err)
			}
			if tt.listID != nil {
				listID = tt.listID(f)
			}
			rec := f.do(http.MethodPost, listID, itemID, tt.body)
			require.Equal(t, tt.want, rec.Code, rec.Body.String())
			if tt.want == 200 {
				var doc itemDoc
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
				assert.Equal(t, true, doc.Data.Attributes["is_substituted"])
				assert.Equal(t, "red onion", doc.Data.Attributes["original_name"])
				assert.Equal(t, "1 cup", doc.Data.Attributes["quantity"])
				assert.Equal(t, "shallots", doc.Data.Attributes["name"])
			}
		})
	}
}

// foreignItemID creates a second list holding an item and returns that item's id.
func (f httpFixture) foreignItemID(t *testing.T) string {
	t.Helper()
	other, err := f.p.Create(f.list.TenantID(), f.list.HouseholdID(), f.list.CreatedBy(), "Other")
	require.NoError(t, err)
	it, err := f.p.AddItem(other.Id(), item.AddInput{Name: "milk"}, "")
	require.NoError(t, err)
	return it.Id().String()
}

func TestRemoveItemSubstitutionHandler(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, f httpFixture)
		list  func(f httpFixture) string
		item  func(f httpFixture) string
		want  int
	}{
		{"substituted", func(t *testing.T, f httpFixture) {
			_, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", nil, "")
			require.NoError(t, err)
		}, nil, nil, 200},
		{"not substituted", nil, nil, nil, 409},
		{"unknown list", nil, func(httpFixture) string { return uuid.NewString() }, nil, 404},
		{"unknown item", nil, nil, func(httpFixture) string { return uuid.NewString() }, 404},
		{"foreign item", nil, nil, func(f httpFixture) string { return f.foreignItemID(t) }, 404},
		{"archived", func(t *testing.T, f httpFixture) {
			_, err := f.p.Archive(f.list.Id())
			require.NoError(t, err)
		}, nil, nil, 409},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newHTTPFixture(t)
			if tt.setup != nil {
				tt.setup(t, f)
			}
			listID, itemID := f.list.Id().String(), f.item.Id().String()
			if tt.list != nil {
				listID = tt.list(f)
			}
			if tt.item != nil {
				itemID = tt.item(f)
			}
			rec := f.do(http.MethodDelete, listID, itemID, "")
			require.Equal(t, tt.want, rec.Code, rec.Body.String())
			if tt.want == 200 {
				var doc itemDoc
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
				assert.Equal(t, false, doc.Data.Attributes["is_substituted"])
				assert.Equal(t, "red onion", doc.Data.Attributes["name"])
				v, ok := doc.Data.Attributes["original_name"]
				assert.True(t, ok)
				assert.Nil(t, v)
			}
		})
	}
}
