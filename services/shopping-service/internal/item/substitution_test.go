package item

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	produceID = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	dairyID   = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

func substitutionFixture(t *testing.T) Model {
	t.Helper()
	m, err := NewBuilder().
		SetId(uuid.New()).
		SetListID(uuid.New()).
		SetName("red onion").
		SetQuantity(ptr("1 cup")).
		SetCategoryID(ptr(produceID)).
		SetCategoryName(ptr("Produce")).
		SetCategorySortOrder(ptr(1)).
		SetChecked(true).
		SetPosition(4).
		SetCreatedAt(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)).
		Build()
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return m
}

func bareFixture(t *testing.T) Model {
	t.Helper()
	m, err := NewBuilder().SetId(uuid.New()).SetListID(uuid.New()).SetName("red onion").Build()
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return m
}

func mustSub(t *testing.T, m Model, name string, c *CategoryRef) Model {
	t.Helper()
	r, err := m.Substitute(name, c)
	if err != nil {
		t.Fatalf("Substitute(%q): %v", name, err)
	}
	return r
}

func eqPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestModel_Substitute(t *testing.T) {
	t.Run("first substitution snapshots originals", func(t *testing.T) {
		m := substitutionFixture(t)
		r := mustSub(t, m, "shallots", nil)
		if r.Name() != "shallots" || !eqPtr(r.Quantity(), ptr("1 cup")) {
			t.Errorf("name/qty: %q %v", r.Name(), r.Quantity())
		}
		if !eqPtr(r.CategoryID(), ptr(produceID)) || !eqPtr(r.CategoryName(), ptr("Produce")) || !eqPtr(r.CategorySortOrder(), ptr(1)) {
			t.Errorf("category changed")
		}
		if !eqPtr(r.OriginalName(), ptr("red onion")) || !eqPtr(r.OriginalQuantity(), ptr("1 cup")) ||
			!eqPtr(r.OriginalCategoryID(), ptr(produceID)) || !eqPtr(r.OriginalCategoryName(), ptr("Produce")) ||
			!eqPtr(r.OriginalCategorySortOrder(), ptr(1)) {
			t.Errorf("originals wrong")
		}
		if !r.Checked() || r.Position() != 4 || r.Id() != m.Id() || r.ListID() != m.ListID() || !r.CreatedAt().Equal(m.CreatedAt()) {
			t.Errorf("unchanged fields changed")
		}
		if m.Name() != "red onion" || m.IsSubstituted() {
			t.Errorf("receiver mutated")
		}
	})

	t.Run("category supplied", func(t *testing.T) {
		r := mustSub(t, substitutionFixture(t), "cream", &CategoryRef{ID: ptr(dairyID), Name: ptr("Dairy"), SortOrder: ptr(3)})
		if !eqPtr(r.CategoryID(), ptr(dairyID)) || !eqPtr(r.CategoryName(), ptr("Dairy")) || !eqPtr(r.CategorySortOrder(), ptr(3)) {
			t.Errorf("category not replaced")
		}
		if !eqPtr(r.OriginalCategoryID(), ptr(produceID)) || !eqPtr(r.OriginalCategoryName(), ptr("Produce")) || !eqPtr(r.OriginalCategorySortOrder(), ptr(1)) {
			t.Errorf("original category wrong")
		}
	})

	t.Run("category with nil name and sort order", func(t *testing.T) {
		r := mustSub(t, substitutionFixture(t), "cream", &CategoryRef{ID: ptr(dairyID)})
		if !eqPtr(r.CategoryID(), ptr(dairyID)) || r.CategoryName() != nil || r.CategorySortOrder() != nil {
			t.Errorf("category wrong")
		}
	})

	t.Run("re-substitution keeps originals", func(t *testing.T) {
		r := mustSub(t, mustSub(t, substitutionFixture(t), "shallots", nil), "leeks", nil)
		if r.Name() != "leeks" || !eqPtr(r.OriginalName(), ptr("red onion")) {
			t.Errorf("got %q %v", r.Name(), r.OriginalName())
		}
	})

	t.Run("re-substitute to current name allowed", func(t *testing.T) {
		r := mustSub(t, mustSub(t, substitutionFixture(t), "shallots", nil), "shallots", nil)
		if r.Name() != "shallots" {
			t.Errorf("got %q", r.Name())
		}
	})

	t.Run("same as original unsubstituted", func(t *testing.T) {
		if _, err := substitutionFixture(t).Substitute("  Red Onion ", nil); err != ErrSubstituteSameAsOriginal {
			t.Errorf("got %v", err)
		}
	})

	t.Run("same as original substituted", func(t *testing.T) {
		m := mustSub(t, substitutionFixture(t), "shallots", nil)
		if _, err := m.Substitute("RED ONION", nil); err != ErrSubstituteSameAsOriginal {
			t.Errorf("got %v", err)
		}
	})

	t.Run("name validation", func(t *testing.T) {
		m := substitutionFixture(t)
		cases := []struct {
			name string
			in   string
			err  error
		}{
			{"empty", "", ErrNameRequired},
			{"blank", "   ", ErrNameRequired},
			{"too long", strings.Repeat("a", 256), ErrNameTooLong},
			{"max", strings.Repeat("a", 255), nil},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if _, err := m.Substitute(c.in, nil); err != c.err {
					t.Errorf("got %v want %v", err, c.err)
				}
			})
		}
	})

	t.Run("trims", func(t *testing.T) {
		if r := mustSub(t, substitutionFixture(t), "  shallots  ", nil); r.Name() != "shallots" {
			t.Errorf("got %q", r.Name())
		}
	})

	t.Run("nil quantity and category", func(t *testing.T) {
		r := mustSub(t, bareFixture(t), "shallots", nil)
		if !eqPtr(r.OriginalName(), ptr("red onion")) || r.OriginalQuantity() != nil || r.OriginalCategoryID() != nil ||
			r.OriginalCategoryName() != nil || r.OriginalCategorySortOrder() != nil {
			t.Errorf("originals wrong")
		}
	})
}

func TestModel_RemoveSubstitution(t *testing.T) {
	t.Run("restores originals after edits", func(t *testing.T) {
		m := substitutionFixture(t)
		sub := mustSub(t, m, "cream", &CategoryRef{ID: ptr(dairyID), Name: ptr("Dairy"), SortOrder: ptr(3)})
		edited, err := CloneModel(sub).SetQuantity(ptr("2 cups")).Build()
		if err != nil {
			t.Fatal(err)
		}
		r, err := edited.RemoveSubstitution()
		if err != nil {
			t.Fatal(err)
		}
		if r.Name() != "red onion" || !eqPtr(r.Quantity(), ptr("1 cup")) || !eqPtr(r.CategoryID(), ptr(produceID)) ||
			!eqPtr(r.CategoryName(), ptr("Produce")) || !eqPtr(r.CategorySortOrder(), ptr(1)) {
			t.Errorf("not restored")
		}
		if r.IsSubstituted() || r.OriginalName() != nil || r.OriginalQuantity() != nil || r.OriginalCategoryID() != nil ||
			r.OriginalCategoryName() != nil || r.OriginalCategorySortOrder() != nil {
			t.Errorf("originals not cleared")
		}
		if !r.Checked() || r.Position() != 4 {
			t.Errorf("checked/position changed")
		}
	})

	t.Run("restores nil quantity and category", func(t *testing.T) {
		sub := mustSub(t, bareFixture(t), "cream", &CategoryRef{ID: ptr(dairyID), Name: ptr("Dairy"), SortOrder: ptr(3)})
		sub, err := CloneModel(sub).SetQuantity(ptr("2")).Build()
		if err != nil {
			t.Fatal(err)
		}
		r, err := sub.RemoveSubstitution()
		if err != nil {
			t.Fatal(err)
		}
		if r.Quantity() != nil || r.CategoryID() != nil || r.CategoryName() != nil || r.CategorySortOrder() != nil {
			t.Errorf("expected nils")
		}
	})

	t.Run("not substituted", func(t *testing.T) {
		if _, err := substitutionFixture(t).RemoveSubstitution(); err != ErrNotSubstituted {
			t.Errorf("got %v", err)
		}
	})
}
