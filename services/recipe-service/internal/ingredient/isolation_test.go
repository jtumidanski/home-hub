package ingredient_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/services/recipe-service/internal/ingredient"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

func (f fixture) processor(ctx context.Context) *ingredient.Processor {
	l, _ := test.NewNullLogger()
	return ingredient.NewProcessor(l, ctx, f.db)
}

func (f fixture) h1Context() context.Context {
	return tenantctx.WithContext(context.Background(), tenantctx.New(f.tenantT, f.h1, uuid.New()))
}

func TestMerge_UpdatesEveryHouseholdInTenant(t *testing.T) {
	f := newFixture(t)

	reassigned, err := f.processor(f.h1Context()).Merge(f.tenantT, f.source, f.target)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if reassigned != 2 {
		t.Errorf("reassigned = %d, want 2", reassigned)
	}
	f.assertRows(t, map[string]uuid.UUID{"H1": f.target, "H2": f.target, "H3": f.source})
	if f.exists(t, &ingredient.Entity{}, f.source) {
		t.Error("source still exists")
	}
}

func TestMergeAndDeleteNeedATenant(t *testing.T) {
	f := newFixture(t)
	p := f.processor(context.Background())

	if _, err := p.Merge(uuid.Nil, f.source, f.target); err == nil {
		t.Error("merge ran without a tenant")
	}
	if err := p.Delete(f.source); err == nil {
		t.Error("delete ran without a tenant")
	}
	f.untouched(t)
	if !f.exists(t, &ingredient.Entity{}, f.source) {
		t.Error("source was deleted")
	}
}

func TestUsageCountCoversTheTenant(t *testing.T) {
	f := newFixture(t)

	got, err := f.processor(f.h1Context()).GetUsageCount(f.source)
	if err != nil || got != 2 {
		t.Errorf("usage count = %d, %v, want 2", got, err)
	}
}

func TestProcessorErrors(t *testing.T) {
	f := newFixture(t)
	p := f.processor(f.h1Context())

	if _, err := p.Merge(f.tenantT, f.source, f.source); !errors.Is(err, ingredient.ErrSameIngredient) {
		t.Errorf("merge into itself: got %v, want ErrSameIngredient", err)
	}
	if _, err := p.Merge(f.tenantT, f.source, f.foreign); !errors.Is(err, ingredient.ErrNotFound) {
		t.Errorf("merge into a foreign ingredient: got %v, want ErrNotFound", err)
	}
	if err := p.RemoveAlias(f.source, uuid.New()); !errors.Is(err, ingredient.ErrNotFound) {
		t.Errorf("remove unknown alias: got %v, want ErrNotFound", err)
	}
}
