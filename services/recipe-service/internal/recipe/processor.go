package recipe

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/jtumidanski/home-hub/services/recipe-service/internal/audit"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/normalization"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/planner"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/recipe/cooklang"
	"github.com/jtumidanski/home-hub/services/recipe-service/internal/recipeimage"
	"github.com/jtumidanski/home-hub/shared/go/model"
	tenantctx "github.com/jtumidanski/home-hub/shared/go/tenant"
)

var (
	ErrNotFound      = errors.New("recipe not found")
	ErrNotDeleted    = errors.New("recipe is not deleted")
	ErrRestoreWindow = errors.New("restore window expired")
)

const restoreWindowDays = 3

type CreateAttrs struct {
	Title           string
	Description     string
	Source          string
	Servings        *int
	PrepTimeMinutes *int
	CookTimeMinutes *int
	SourceURL       string
	Tags            []string
}

type UpdateAttrs struct {
	Title           *string
	Description     *string
	Source          *string
	Servings        *int
	PrepTimeMinutes *int
	CookTimeMinutes *int
	SourceURL       *string
	Tags            *[]string
}

type Processor struct {
	l   logrus.FieldLogger
	ctx context.Context
	db  *gorm.DB
}

func NewProcessor(l logrus.FieldLogger, ctx context.Context, db *gorm.DB) *Processor {
	return &Processor{l: l, ctx: ctx, db: db}
}

func (p *Processor) ByIDProvider(id uuid.UUID) model.Provider[Model] {
	return model.Map(Make)(getByID(id)(p.db.WithContext(p.ctx)))
}

func (p *Processor) Create(tenantID, householdID uuid.UUID, attrs CreateAttrs) (Model, cooklang.ParseResult, error) {
	if _, err := NewBuilder().SetTitle(attrs.Title).SetSource(attrs.Source).Build(); err != nil {
		return Model{}, cooklang.ParseResult{}, err
	}

	parseErrors := cooklang.Validate(attrs.Source)
	if len(parseErrors) > 0 {
		return Model{}, cooklang.ParseResult{Errors: parseErrors}, errors.New("invalid cooklang syntax")
	}

	parsed := cooklang.Parse(attrs.Source)

	// Derive tags from Cooklang metadata, merging with any explicitly provided tags
	tags := normalizeTags(mergeStringSlices(parsed.Metadata.Tags, attrs.Tags))

	// Derive fields from Cooklang metadata if not explicitly provided
	sourceURL := attrs.SourceURL
	if sourceURL == "" && parsed.Metadata.Source != "" {
		sourceURL = parsed.Metadata.Source
	}
	servings := attrs.Servings
	if servings == nil && parsed.Metadata.Servings != "" {
		servings = cooklang.ParseServings(parsed.Metadata.Servings)
	}
	prepTime := attrs.PrepTimeMinutes
	if prepTime == nil && parsed.Metadata.PrepTime != "" {
		prepTime = cooklang.ParseMinutes(parsed.Metadata.PrepTime)
	}
	cookTime := attrs.CookTimeMinutes
	if cookTime == nil && parsed.Metadata.CookTime != "" {
		cookTime = cooklang.ParseMinutes(parsed.Metadata.CookTime)
	}
	title := attrs.Title
	if title == "" && parsed.Metadata.Title != "" {
		title = parsed.Metadata.Title
	}

	var desc *string
	if attrs.Description != "" {
		desc = &attrs.Description
	}
	var srcURL *string
	if sourceURL != "" {
		srcURL = &sourceURL
	}

	e, err := create(p.db.WithContext(p.ctx), tenantID, householdID, title, attrs.Source, desc, srcURL, servings, prepTime, cookTime, tags)
	if err != nil {
		return Model{}, cooklang.ParseResult{}, err
	}

	m, err := Make(e)
	if err != nil {
		return Model{}, cooklang.ParseResult{}, err
	}
	p.emitAudit(m.Id(), "recipe.created")
	return m, parsed, nil
}

// GetByIDs fetches recipes (with tags) for many ids and returns them keyed by
// recipe id. Soft-deleted recipes are excluded. Empty input returns an empty
// map without hitting the database.
func (p *Processor) GetByIDs(ids []uuid.UUID) (map[uuid.UUID]Model, error) {
	result := make(map[uuid.UUID]Model)
	if len(ids) == 0 {
		return result, nil
	}
	entities, err := getByIDs(ids)(p.db.WithContext(p.ctx))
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

func (p *Processor) Get(id uuid.UUID) (Model, cooklang.ParseResult, error) {
	m, err := p.ByIDProvider(id)()
	if err != nil {
		return Model{}, cooklang.ParseResult{}, ErrNotFound
	}
	return m, cooklang.Parse(m.Source()), nil
}

func (p *Processor) List(filters ListFilters) ([]Model, map[uuid.UUID]recipeUsageResult, int64, error) {
	if filters.Page < 1 {
		filters.Page = 1
	}
	if filters.PageSize < 1 || filters.PageSize > 100 {
		filters.PageSize = 20
	}

	entities, usageMap, total, err := getAll(filters)(p.db.WithContext(p.ctx))
	if err != nil {
		return nil, nil, 0, err
	}

	models := make([]Model, 0, len(entities))
	for _, e := range entities {
		m, err := Make(e)
		if err != nil {
			return nil, nil, 0, err
		}
		models = append(models, m)
	}
	return models, usageMap, total, nil
}

func (p *Processor) Update(id uuid.UUID, attrs UpdateAttrs) (Model, cooklang.ParseResult, error) {
	e, err := getByID(id)(p.db.WithContext(p.ctx))()
	if err != nil {
		return Model{}, cooklang.ParseResult{}, ErrNotFound
	}

	if attrs.Title != nil {
		e.Title = *attrs.Title
	}
	if attrs.Description != nil {
		e.Description = attrs.Description
	}
	if attrs.Source != nil {
		parseErrors := cooklang.Validate(*attrs.Source)
		if len(parseErrors) > 0 {
			return Model{}, cooklang.ParseResult{Errors: parseErrors}, errors.New("invalid cooklang syntax")
		}
		e.Source = *attrs.Source

		// Re-derive tags and source URL from updated Cooklang metadata
		parsed := cooklang.Parse(*attrs.Source)
		if len(parsed.Metadata.Tags) > 0 {
			derivedTags := normalizeTags(parsed.Metadata.Tags)
			if err := replaceTags(p.db.WithContext(p.ctx), id, derivedTags); err != nil {
				return Model{}, cooklang.ParseResult{}, err
			}
		}
		if parsed.Metadata.Source != "" && (e.SourceURL == nil || *e.SourceURL == "") {
			e.SourceURL = &parsed.Metadata.Source
		}
		// Re-derive servings, prep time, and cook time from metadata when
		// the source changes and no explicit override was provided.
		if attrs.Servings == nil && parsed.Metadata.Servings != "" {
			e.Servings = cooklang.ParseServings(parsed.Metadata.Servings)
		}
		if attrs.PrepTimeMinutes == nil && parsed.Metadata.PrepTime != "" {
			e.PrepTimeMinutes = cooklang.ParseMinutes(parsed.Metadata.PrepTime)
		}
		if attrs.CookTimeMinutes == nil && parsed.Metadata.CookTime != "" {
			e.CookTimeMinutes = cooklang.ParseMinutes(parsed.Metadata.CookTime)
		}
	}
	if attrs.Servings != nil {
		e.Servings = attrs.Servings
	}
	if attrs.PrepTimeMinutes != nil {
		e.PrepTimeMinutes = attrs.PrepTimeMinutes
	}
	if attrs.CookTimeMinutes != nil {
		e.CookTimeMinutes = attrs.CookTimeMinutes
	}
	if attrs.SourceURL != nil {
		e.SourceURL = attrs.SourceURL
	}

	if _, err := update(p.db.WithContext(p.ctx), &e); err != nil {
		return Model{}, cooklang.ParseResult{}, err
	}

	if attrs.Tags != nil && attrs.Source == nil {
		if err := replaceTags(p.db.WithContext(p.ctx), id, *attrs.Tags); err != nil {
			return Model{}, cooklang.ParseResult{}, err
		}
	}

	// Re-fetch to get updated tags
	m, err := p.ByIDProvider(id)()
	if err != nil {
		return Model{}, cooklang.ParseResult{}, err
	}
	p.emitAudit(id, "recipe.updated")
	return m, cooklang.Parse(m.Source()), nil
}

func (p *Processor) Delete(id uuid.UUID) error {
	changed, err := softDelete(p.db.WithContext(p.ctx), id)
	if err != nil {
		return err
	}
	// Deleting an absent recipe still succeeds; only a real change is audited.
	if changed > 0 {
		p.emitAudit(id, "recipe.deleted")
	}
	return nil
}

func (p *Processor) Restore(id uuid.UUID) (Model, cooklang.ParseResult, error) {
	m, err := model.Map(Make)(getDeletedByID(id)(p.db.WithContext(p.ctx)))()
	if err != nil {
		return Model{}, cooklang.ParseResult{}, ErrNotFound
	}
	if !m.IsDeleted() {
		return Model{}, cooklang.ParseResult{}, ErrNotDeleted
	}
	if time.Since(*m.DeletedAt()) > restoreWindowDays*24*time.Hour {
		return Model{}, cooklang.ParseResult{}, ErrRestoreWindow
	}

	if err := restore(p.db.WithContext(p.ctx), id); err != nil {
		return Model{}, cooklang.ParseResult{}, err
	}

	if err := createRestoration(p.db.WithContext(p.ctx), id); err != nil {
		p.l.WithError(err).Warn("Failed to record restoration")
	}

	restored, err := p.ByIDProvider(id)()
	if err != nil {
		return Model{}, cooklang.ParseResult{}, err
	}
	p.emitAudit(id, "recipe.restored")
	return restored, cooklang.Parse(restored.Source()), nil
}

func (p *Processor) ListTags() ([]TagCount, error) {
	t, ok := tenantctx.FromContext(p.ctx)
	if !ok {
		return []TagCount{}, nil
	}
	return getAllTags(p.db.WithContext(p.ctx), t.Id(), t.HouseholdId())
}

func (p *Processor) ParseSource(source string) cooklang.ParseResult {
	result := cooklang.Parse(source)
	result.Errors = cooklang.Validate(source)
	return result
}

func (p *Processor) emitAudit(entityID uuid.UUID, action string) {
	t, ok := tenantctx.FromContext(p.ctx)
	if !ok {
		return
	}
	audit.Emit(p.l, p.db.WithContext(p.ctx), t.Id(), "recipe", entityID, action, t.UserId(), nil)
}

func mergeStringSlices(slices ...[]string) []string {
	var result []string
	for _, s := range slices {
		result = append(result, s...)
	}
	return result
}

func normalizeTags(tags []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, t := range tags {
		normalized := strings.ToLower(strings.TrimSpace(t))
		if normalized != "" && !seen[normalized] {
			seen[normalized] = true
			result = append(result, normalized)
		}
	}
	return result
}

// Cross-domain orchestration methods

func (p *Processor) GetIngredients(recipeID uuid.UUID) ([]normalization.Model, error) {
	normProc := normalization.NewProcessor(p.l, p.ctx, p.db)
	return normProc.GetByRecipeID(recipeID)
}

func (p *Processor) NormalizeIngredients(tenantID, householdID, recipeID uuid.UUID, ingredients []cooklang.Ingredient) ([]normalization.Model, error) {
	normProc := normalization.NewProcessor(p.l, p.ctx, p.db)
	parsed := make([]normalization.ParsedIngredient, len(ingredients))
	for i, ing := range ingredients {
		parsed[i] = normalization.ParsedIngredient{Name: ing.Name, Quantity: ing.Quantity, Unit: ing.Unit}
	}
	return normProc.NormalizeIngredients(tenantID, householdID, recipeID, parsed)
}

func (p *Processor) ReconcileIngredients(tenantID, householdID, recipeID uuid.UUID, ingredients []cooklang.Ingredient) ([]normalization.Model, error) {
	normProc := normalization.NewProcessor(p.l, p.ctx, p.db)
	parsed := make([]normalization.ParsedIngredient, len(ingredients))
	for i, ing := range ingredients {
		parsed[i] = normalization.ParsedIngredient{Name: ing.Name, Quantity: ing.Quantity, Unit: ing.Unit}
	}
	return normProc.ReconcileIngredients(tenantID, householdID, recipeID, parsed)
}

func (p *Processor) PreviewNormalization(tenantID uuid.UUID, ingredients []cooklang.Ingredient) []normalization.PreviewResult {
	normProc := normalization.NewProcessor(p.l, p.ctx, p.db)
	parsed := make([]normalization.ParsedIngredient, len(ingredients))
	for i, ing := range ingredients {
		parsed[i] = normalization.ParsedIngredient{Name: ing.Name, Quantity: ing.Quantity, Unit: ing.Unit}
	}
	return normProc.PreviewNormalization(tenantID, parsed)
}

func (p *Processor) GetOrUpdatePlannerConfig(recipeID uuid.UUID, config *RestPlannerConfigModel) (*RestPlannerConfigModel, planner.Readiness, error) {
	plannerProc := planner.NewProcessor(p.l, p.ctx, p.db)
	if config != nil {
		attrs := toPlannerAttrs(config)
		pc, err := plannerProc.CreateOrUpdate(recipeID, attrs)
		if err != nil {
			return nil, planner.Readiness{}, err
		}
		restConfig := toPlannerRestModel(&pc)
		// Need servings from the recipe for readiness computation
		m, err := p.ByIDProvider(recipeID)()
		if err != nil {
			return restConfig, planner.ComputeReadiness(&pc, nil), nil
		}
		return restConfig, planner.ComputeReadiness(&pc, m.Servings()), nil
	}
	return nil, planner.Readiness{}, nil
}

func (p *Processor) BuildDetailEnrichment(m Model, ingredients []normalization.Model) DetailEnrichment {
	enrichment := DetailEnrichment{
		Ingredients: normalization.TransformSlice(ingredients),
	}
	plannerProc := planner.NewProcessor(p.l, p.ctx, p.db)
	if pc, err := plannerProc.GetByRecipeID(m.Id()); err == nil {
		enrichment.PlannerConfig = toPlannerRestModel(&pc)
		enrichment.Readiness = planner.ComputeReadiness(&pc, m.Servings())
	} else {
		enrichment.Readiness = planner.ComputeReadiness(nil, m.Servings())
	}
	imgProc := recipeimage.NewProcessor(p.l, p.ctx, p.db)
	if img, err := imgProc.GetByRecipeID(m.Id()); err == nil {
		enrichment.Image = toImageRestModel(img)
	} else if !errors.Is(err, recipeimage.ErrImageNotFound) {
		p.l.WithError(err).Error("Failed to fetch recipe image for detail enrichment")
	}
	return enrichment
}

// BuildListEnrichments computes ListEnrichment values for many recipes using
// batched fetches for normalized ingredients and planner configs. The result
// preserves the input ordering. Compared with calling BuildListEnrichment per
// model, this issues exactly three extra queries regardless of page size.
func (p *Processor) BuildListEnrichments(models []Model) []ListEnrichment {
	enrichments := make([]ListEnrichment, len(models))
	if len(models) == 0 {
		return enrichments
	}

	recipeIDs := make([]uuid.UUID, len(models))
	for i, m := range models {
		recipeIDs[i] = m.Id()
	}

	normProc := normalization.NewProcessor(p.l, p.ctx, p.db)
	plannerProc := planner.NewProcessor(p.l, p.ctx, p.db)

	normByRecipe, err := normProc.GetByRecipeIDs(recipeIDs)
	if err != nil {
		p.l.WithError(err).Error("Failed to batch-fetch normalized ingredients for list enrichment")
		normByRecipe = map[uuid.UUID][]normalization.Model{}
	}
	plannerByRecipe, err := plannerProc.GetByRecipeIDs(recipeIDs)
	if err != nil {
		p.l.WithError(err).Error("Failed to batch-fetch planner configs for list enrichment")
		plannerByRecipe = map[uuid.UUID]planner.Model{}
	}
	imgProc := recipeimage.NewProcessor(p.l, p.ctx, p.db)
	imagesByRecipe, err := imgProc.GetByRecipeIDs(recipeIDs)
	if err != nil {
		p.l.WithError(err).Error("Failed to batch-fetch recipe images for list enrichment")
		imagesByRecipe = map[uuid.UUID]recipeimage.Model{}
	}

	for i, m := range models {
		e := ListEnrichment{}
		if ingredients, ok := normByRecipe[m.Id()]; ok {
			e.TotalIngredients = len(ingredients)
			for _, ing := range ingredients {
				if ing.NormalizationStatus() != normalization.StatusUnresolved {
					e.ResolvedIngredients++
				}
			}
		}
		if pc, ok := plannerByRecipe[m.Id()]; ok {
			e.PlannerReady = planner.ComputeReadiness(&pc, m.Servings()).Ready
			e.Classification = pc.Classification()
		}
		if img, ok := imagesByRecipe[m.Id()]; ok {
			e.Image = toImageRestModel(img)
		}
		enrichments[i] = e
	}
	return enrichments
}

func (p *Processor) GetRecipeUsage(recipeIDs []uuid.UUID, tenantID, householdID uuid.UUID) map[uuid.UUID]recipeUsageResult {
	return getRecipeUsageFromPlanItems(p.db.WithContext(p.ctx), recipeIDs, tenantID, householdID)
}

// Helper functions for cross-domain type conversion

func toPlannerAttrs(pc *RestPlannerConfigModel) planner.ConfigAttrs {
	attrs := planner.ConfigAttrs{
		ServingsYield:      pc.ServingsYield,
		EatWithinDays:      pc.EatWithinDays,
		MinGapDays:         pc.MinGapDays,
		MaxConsecutiveDays: pc.MaxConsecutiveDays,
	}
	if pc.Classification != "" {
		attrs.Classification = &pc.Classification
	}
	return attrs
}

func toImageRestModel(m recipeimage.Model) *RestImageModel {
	thumb, full := recipeimage.URLs(m.RecipeID(), m.Id())
	return &RestImageModel{ThumbURL: thumb, FullURL: full, Width: m.Width(), Height: m.Height()}
}

func toPlannerRestModel(pc *planner.Model) *RestPlannerConfigModel {
	return &RestPlannerConfigModel{
		Classification:     pc.Classification(),
		ServingsYield:      pc.ServingsYield(),
		EatWithinDays:      pc.EatWithinDays(),
		MinGapDays:         pc.MinGapDays(),
		MaxConsecutiveDays: pc.MaxConsecutiveDays(),
	}
}
