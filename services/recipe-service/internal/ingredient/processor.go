package ingredient

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/shared/go/model"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

var (
	ErrNotFound       = errors.New("canonical ingredient not found")
	ErrAliasConflict  = errors.New("alias conflicts with existing canonical ingredient name or alias")
	ErrSameIngredient = errors.New("source and target ingredient must differ")
	errNoTenant       = errors.New("tenant not found in context")
)

type Processor struct {
	l   logrus.FieldLogger
	ctx context.Context
	db  *gorm.DB
}

func NewProcessor(l logrus.FieldLogger, ctx context.Context, db *gorm.DB) *Processor {
	return &Processor{l: l, ctx: ctx, db: db}
}

func (p *Processor) tenant() (tenantctx.Tenant, error) {
	t, ok := tenantctx.FromContext(p.ctx)
	if !ok {
		return tenantctx.Tenant{}, errNoTenant
	}
	return t, nil
}

// find loads an ingredient of the given tenant. Only a missing row is
// ErrNotFound.
func find(db *gorm.DB, tenantID, id uuid.UUID) (Entity, error) {
	e, err := GetByTenantAndID(tenantID, id)(db)()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Entity{}, ErrNotFound
	}
	return e, err
}

func (p *Processor) ByIDProvider(id uuid.UUID) model.Provider[Model] {
	t, err := p.tenant()
	if err != nil {
		return model.ErrorProvider[Model](err)
	}
	return model.Map(Make)(func() (Entity, error) {
		return find(p.db.WithContext(p.ctx), t.Id(), id)
	})
}

func (p *Processor) Create(tenantID uuid.UUID, name, displayName, unitFamily string, categoryID *uuid.UUID) (Model, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if _, err := NewBuilder().SetName(normalized).SetUnitFamily(unitFamily).Build(); err != nil {
		return Model{}, err
	}

	now := time.Now().UTC()
	var dn *string
	if displayName != "" {
		dn = &displayName
	}
	var uf *string
	if unitFamily != "" {
		uf = &unitFamily
	}

	e := Entity{
		Id: uuid.New(), TenantId: tenantID,
		Name: normalized, DisplayName: dn, UnitFamily: uf,
		CategoryId: categoryID,
		CreatedAt:  now, UpdatedAt: now,
	}
	if err := createEntity(p.db.WithContext(p.ctx), &e); err != nil {
		return Model{}, err
	}

	e.Aliases = []AliasEntity{}
	return Make(e)
}

func (p *Processor) Get(id uuid.UUID) (Model, error) {
	return p.ByIDProvider(id)()
}

// GetByIDs fetches canonical ingredients (with aliases) for many ids and
// returns them keyed by ingredient id. Empty input returns an empty map
// without hitting the database.
func (p *Processor) GetByIDs(ids []uuid.UUID) (map[uuid.UUID]Model, error) {
	result := make(map[uuid.UUID]Model)
	if len(ids) == 0 {
		return result, nil
	}
	entities, err := GetByIDs(ids)(p.db.WithContext(p.ctx))
	if err != nil {
		return nil, err
	}
	for _, e := range entities {
		m, err := Make(e)
		if err != nil {
			return nil, err
		}
		result[e.Id] = m
	}
	return result, nil
}

func (p *Processor) Search(tenantID uuid.UUID, query string, page, pageSize int) ([]Model, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	entities, total, err := search(tenantID, query, page, pageSize)(p.db.WithContext(p.ctx))
	if err != nil {
		return nil, 0, err
	}

	models := make([]Model, len(entities))
	for i, e := range entities {
		m, err := Make(e)
		if err != nil {
			return nil, 0, err
		}
		models[i] = m
	}
	return models, total, nil
}

type UpdateCategoryOpt struct {
	Set   bool       // true means the caller wants to change the category
	Value *uuid.UUID // nil = clear category, non-nil = assign category
}

func (p *Processor) Update(id uuid.UUID, name, displayName, unitFamily *string, categoryOpt *UpdateCategoryOpt) (Model, error) {
	t, err := p.tenant()
	if err != nil {
		return Model{}, err
	}
	e, err := find(p.db.WithContext(p.ctx), t.Id(), id)
	if err != nil {
		return Model{}, err
	}

	if name != nil {
		e.Name = strings.ToLower(strings.TrimSpace(*name))
	}
	if displayName != nil {
		e.DisplayName = displayName
	}
	if unitFamily != nil {
		if *unitFamily == "" {
			e.UnitFamily = nil
		} else {
			if !ValidUnitFamily(*unitFamily) {
				return Model{}, ErrInvalidUnitFamily
			}
			e.UnitFamily = unitFamily
		}
	}
	if categoryOpt != nil && categoryOpt.Set {
		e.CategoryId = categoryOpt.Value
	}

	if err := saveEntity(p.db.WithContext(p.ctx), &e); err != nil {
		return Model{}, err
	}
	return Make(e)
}

// Delete removes an ingredient and returns every recipe ingredient of the tenant
// that referenced it to unresolved, in one transaction.
func (p *Processor) Delete(id uuid.UUID) error {
	t, err := p.tenant()
	if err != nil {
		return err
	}
	return p.db.WithContext(p.ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := find(tx, t.Id(), id); err != nil {
			return err
		}
		if err := nullifyReferences(tx, t.Id(), id); err != nil {
			return err
		}
		return deleteEntity(tx, t.Id(), id)
	})
}

// Merge moves every recipe ingredient of the tenant from the source ingredient
// to the target and deletes the source, in one transaction. It returns the
// number of recipe ingredients moved.
func (p *Processor) Merge(tenantID, sourceID, targetID uuid.UUID) (int64, error) {
	if tenantID == uuid.Nil {
		return 0, errNoTenant
	}
	if sourceID == targetID {
		return 0, ErrSameIngredient
	}

	var reassigned int64
	err := p.db.WithContext(p.ctx).Transaction(func(tx *gorm.DB) error {
		for _, id := range []uuid.UUID{sourceID, targetID} {
			if _, err := find(tx, tenantID, id); err != nil {
				return err
			}
		}
		count, err := reassignCanonical(tx, tenantID, sourceID, targetID)
		if err != nil {
			return err
		}
		reassigned = count
		return deleteEntity(tx, tenantID, sourceID)
	})
	if err != nil {
		return 0, err
	}
	return reassigned, nil
}

func (p *Processor) AddAlias(tenantID, ingredientID uuid.UUID, aliasName string) (AliasEntity, error) {
	normalized := strings.ToLower(strings.TrimSpace(aliasName))

	if _, err := find(p.db.WithContext(p.ctx), tenantID, ingredientID); err != nil {
		return AliasEntity{}, err
	}

	// Check if alias conflicts with an existing canonical name
	if _, err := GetByName(tenantID, normalized)(p.db.WithContext(p.ctx))(); err == nil {
		return AliasEntity{}, ErrAliasConflict
	}
	// Check if alias already exists
	if _, _, err := GetByAlias(tenantID, normalized)(p.db.WithContext(p.ctx)); err == nil {
		return AliasEntity{}, ErrAliasConflict
	}

	alias := AliasEntity{
		Id:                    uuid.New(),
		TenantId:              tenantID,
		CanonicalIngredientId: ingredientID,
		Name:                  normalized,
		CreatedAt:             time.Now().UTC(),
	}
	if err := createAlias(p.db.WithContext(p.ctx), &alias); err != nil {
		return AliasEntity{}, err
	}
	return alias, nil
}

// RemoveAlias deletes an alias of the given ingredient.
func (p *Processor) RemoveAlias(ingredientID, aliasID uuid.UUID) error {
	t, err := p.tenant()
	if err != nil {
		return err
	}
	removed, err := deleteAlias(p.db.WithContext(p.ctx), t.Id(), ingredientID, aliasID)
	if err != nil {
		return err
	}
	if removed == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *Processor) GetUsageCount(id uuid.UUID) (int64, error) {
	t, err := p.tenant()
	if err != nil {
		return 0, err
	}
	return getUsageCount(p.db.WithContext(p.ctx), t.Id(), id)
}

func (p *Processor) GetIngredientRecipes(id uuid.UUID, page, pageSize int) ([]RecipeRef, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	t, err := p.tenant()
	if err != nil {
		return nil, 0, err
	}
	return getIngredientRecipes(p.db.WithContext(p.ctx), t.Id(), t.HouseholdId(), id, page, pageSize)
}

func (p *Processor) SearchWithUsage(tenantID uuid.UUID, query string, categoryFilter string, page, pageSize int) ([]Model, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}

	entities, total, err := searchWithUsage(tenantID, query, categoryFilter, page, pageSize)(p.db.WithContext(p.ctx))
	if err != nil {
		return nil, 0, err
	}

	models := make([]Model, len(entities))
	for i, e := range entities {
		m, err := Make(e.Entity)
		if err != nil {
			return nil, 0, err
		}
		models[i] = m.WithUsageCount(int(e.UsageCount))
	}
	return models, total, nil
}

func (p *Processor) BulkCategorize(tenantID uuid.UUID, ingredientIDs []uuid.UUID, categoryID uuid.UUID) error {
	return bulkUpdateCategory(p.db.WithContext(p.ctx), ingredientIDs, tenantID, categoryID)
}

// LookupByName resolves a free-form ingredient name to a canonical ingredient
// for the given tenant. It tries (in order): exact name match, alias match,
// then a normalized variant (strips leading articles and a trailing plural
// 's') against both names and aliases. Returns (model, true, nil) on a match,
// (Model{}, false, nil) on a clean miss, and (Model{}, false, err) for any
// database error other than "not found".
func (p *Processor) LookupByName(tenantID uuid.UUID, name string) (Model, bool, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return Model{}, false, nil
	}

	candidates := []string{normalized}
	if alt := lookupNormalizeText(normalized); alt != normalized && alt != "" {
		candidates = append(candidates, alt)
	}

	for _, candidate := range candidates {
		if e, err := GetByName(tenantID, candidate)(p.db.WithContext(p.ctx))(); err == nil {
			m, err := Make(e)
			if err != nil {
				return Model{}, false, err
			}
			return m, true, nil
		}
		if e, _, err := GetByAlias(tenantID, candidate)(p.db.WithContext(p.ctx)); err == nil {
			m, err := Make(*e)
			if err != nil {
				return Model{}, false, err
			}
			return m, true, nil
		}
	}
	return Model{}, false, nil
}

// lookupNormalizeText strips leading articles and a trailing plural 's' so
// that "the eggs" matches a canonical entry stored as "egg". Mirrors the
// normalization package's helper but kept private here to avoid an import
// cycle on a four-line function.
func lookupNormalizeText(s string) string {
	for _, article := range []string{"the ", "a ", "an "} {
		if strings.HasPrefix(s, article) {
			s = s[len(article):]
			break
		}
	}
	fields := strings.Fields(s)
	s = strings.Join(fields, " ")
	if len(s) > 1 && strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ss") {
		s = s[:len(s)-1]
	}
	return strings.TrimSpace(s)
}

func (p *Processor) CountByCategory(tenantID uuid.UUID) (map[uuid.UUID]int, error) {
	return countByCategory(tenantID)(p.db.WithContext(p.ctx))
}

func (p *Processor) Suggest(tenantID uuid.UUID, prefix string, limit int) ([]Model, error) {
	if limit < 1 || limit > 50 {
		limit = 20
	}
	entities, err := suggestByPrefix(tenantID, prefix, limit)(p.db.WithContext(p.ctx))
	if err != nil {
		return nil, err
	}
	models := make([]Model, len(entities))
	for i, e := range entities {
		m, err := Make(e)
		if err != nil {
			return nil, err
		}
		models[i] = m
	}
	return models, nil
}
