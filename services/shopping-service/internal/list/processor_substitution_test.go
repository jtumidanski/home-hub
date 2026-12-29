package list

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jtumidanski/home-hub/services/shopping-service/internal/categoryclient"
	"github.com/jtumidanski/home-hub/services/shopping-service/internal/item"
	"github.com/jtumidanski/home-hub/services/shopping-service/internal/recipeclient"
)

type substFixture struct {
	p         *Processor
	list      Model
	item      item.Model
	produceID uuid.UUID
	recCalls  *int32
}

// recipeStatus: 200 hit, 404 miss, 500 error.
func newSubstFixture(t *testing.T, recipeStatus, catStatus int) substFixture {
	t.Helper()
	produceID := uuid.New()
	var calls int32
	rec := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if recipeStatus != http.StatusOK {
			w.WriteHeader(recipeStatus)
			return
		}
		_, _ = fmt.Fprintf(w, `{"data":{"id":"%s","type":"ingredients","attributes":{"name":"shallot","display_name":"Shallot","category_id":"%s"}}}`, uuid.New(), produceID)
	}))
	t.Cleanup(rec.Close)
	cat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if catStatus != http.StatusOK {
			w.WriteHeader(catStatus)
			return
		}
		_, _ = fmt.Fprintf(w, `{"data":[{"id":"%s","type":"categories","attributes":{"name":"Produce","sort_order":1}}]}`, produceID)
	}))
	t.Cleanup(cat.Close)

	db := setupTestDB(t)
	tenantID := uuid.New()
	ctx := testContext(tenantID)
	l, _ := test.NewNullLogger()
	p := NewProcessor(l, ctx, db, categoryclient.New(cat.URL), recipeclient.New(rec.URL))
	lst := createTestList(t, p, tenantID, testHouseholdID, uuid.New(), "L")

	dairyID := uuid.New()
	dairy, sort := "Dairy", 2
	it, err := item.NewProcessor(l, ctx, db).Add(item.AddInput{ListID: lst.Id(), Name: "onion", CategoryID: &dairyID, CategoryName: &dairy, CategorySortOrder: &sort})
	require.NoError(t, err)
	return substFixture{p: p, list: lst, item: it, produceID: produceID, recCalls: &calls}
}

func assertDairy(t *testing.T, m item.Model) {
	t.Helper()
	require.NotNil(t, m.CategoryName())
	assert.Equal(t, "Dairy", *m.CategoryName())
}

func TestProcessor_SubstituteItem_AutoCategorizeHit(t *testing.T) {
	f := newSubstFixture(t, 200, 200)
	m, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", nil, "tok")
	require.NoError(t, err)
	require.NotNil(t, m.CategoryName())
	assert.Equal(t, "Produce", *m.CategoryName())
	require.NotNil(t, m.CategorySortOrder())
	assert.Equal(t, 1, *m.CategorySortOrder())
	assert.Equal(t, f.produceID, *m.CategoryID())
	assert.True(t, m.IsSubstituted())
	require.NotNil(t, m.OriginalCategoryName())
	assert.Equal(t, "Dairy", *m.OriginalCategoryName())
}

func TestProcessor_SubstituteItem_LookupMissKeepsCategory(t *testing.T) {
	f := newSubstFixture(t, 404, 200)
	m, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", nil, "tok")
	require.NoError(t, err)
	assertDairy(t, m)
}

func TestProcessor_SubstituteItem_LookupErrorKeepsCategory(t *testing.T) {
	f := newSubstFixture(t, 500, 200)
	m, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", nil, "tok")
	require.NoError(t, err)
	assertDairy(t, m)
}

func TestProcessor_SubstituteItem_ExplicitCategoryEnriched(t *testing.T) {
	f := newSubstFixture(t, 200, 200)
	m, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", &f.produceID, "tok")
	require.NoError(t, err)
	require.NotNil(t, m.CategoryName())
	assert.Equal(t, "Produce", *m.CategoryName())
	assert.Equal(t, 1, *m.CategorySortOrder())
	assert.Zero(t, atomic.LoadInt32(f.recCalls))
}

func TestProcessor_SubstituteItem_EnrichFailureKeepsID(t *testing.T) {
	f := newSubstFixture(t, 200, 500)
	m, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", &f.produceID, "tok")
	require.NoError(t, err)
	require.NotNil(t, m.CategoryID())
	assert.Equal(t, f.produceID, *m.CategoryID())
	assert.Nil(t, m.CategoryName())
	assert.Nil(t, m.CategorySortOrder())
}

func TestProcessor_SubstituteItem_BlankNameSkipsLookup(t *testing.T) {
	f := newSubstFixture(t, 200, 200)
	_, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "   ", nil, "tok")
	assert.ErrorIs(t, err, item.ErrNameRequired)
	assert.Zero(t, atomic.LoadInt32(f.recCalls))
}

func TestProcessor_SubstituteItem_ArchivedList(t *testing.T) {
	f := newSubstFixture(t, 200, 200)
	_, err := f.p.Archive(f.list.Id())
	require.NoError(t, err)
	_, err = f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", nil, "tok")
	assert.ErrorIs(t, err, ErrArchived)
}

func TestProcessor_RemoveItemSubstitution_ArchivedList(t *testing.T) {
	f := newSubstFixture(t, 200, 200)
	_, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", nil, "tok")
	require.NoError(t, err)
	_, err = f.p.Archive(f.list.Id())
	require.NoError(t, err)
	_, err = f.p.RemoveItemSubstitution(f.list.Id(), f.item.Id())
	assert.ErrorIs(t, err, ErrArchived)
}

func TestProcessor_SubstituteItem_OtherTenantList(t *testing.T) {
	f := newSubstFixture(t, 200, 200)
	other := NewProcessor(f.p.l, testContext(uuid.New()), f.p.db, nil, nil)
	_, err := other.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", nil, "tok")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestProcessor_SubstituteItem_ForeignItem(t *testing.T) {
	f := newSubstFixture(t, 200, 200)
	listB := createTestList(t, f.p, f.list.TenantID(), testHouseholdID, uuid.New(), "B")
	_, err := f.p.SubstituteItem(listB.Id(), f.item.Id(), "shallots", nil, "tok")
	assert.ErrorIs(t, err, item.ErrNotFound)
}

func TestProcessor_RemoveItemSubstitution_Restores(t *testing.T) {
	f := newSubstFixture(t, 200, 200)
	_, err := f.p.SubstituteItem(f.list.Id(), f.item.Id(), "shallots", &f.produceID, "tok")
	require.NoError(t, err)
	p := NewProcessor(f.p.l, f.p.ctx, f.p.db, nil, nil)
	m, err := p.RemoveItemSubstitution(f.list.Id(), f.item.Id())
	require.NoError(t, err)
	assert.Equal(t, "onion", m.Name())
	assert.False(t, m.IsSubstituted())
	assertDairy(t, m)
}
