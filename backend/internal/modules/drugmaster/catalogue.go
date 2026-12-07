package drugmaster

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"gorm.io/gorm"
)

const catalogueQuery = `SELECT p.product_id,p.version_id,p.formulation_id,f.id AS formulation_version_id,
 r.id AS release_id,r.source_name,r.source_version,r.licence_ref,p.brand_name,p.manufacturer,
 f.label AS formulation_label,f.dose_form,f.route,f.regulatory_class,f.ndps,p.valid_from,
 p.pack_size,p.unit_of_issue,p.gtin,p.hsn_code
 FROM (` + productQuery + `) p
 JOIN drugmaster_releases r ON r.id=p.release_id
 JOIN LATERAL (SELECT x.* FROM drugmaster_formulation_versions x JOIN drugmaster_releases fr ON fr.id=x.release_id
 WHERE x.formulation_id=p.formulation_id AND x.valid_from<=` + todayIST + `
 ORDER BY x.valid_from DESC,fr.sequence DESC LIMIT 1) f ON true `

func catalogueProducts(tx *gorm.DB, predicate string, args ...any) ([]stockproduct.CatalogueProduct, error) {
	return catalogueProductsWithLimit(tx, 21, predicate, args...)
}

func catalogueProductsWithLimit(tx *gorm.DB, limit int, predicate string, args ...any) ([]stockproduct.CatalogueProduct, error) {
	if limit < 1 || limit > stockproduct.CatalogueBatchLimit {
		return nil, stockproduct.ErrIneligible
	}
	rows := []stockproduct.CatalogueProduct{}
	if err := tx.Raw(catalogueQuery+predicate+` LIMIT `+strconv.Itoa(limit), args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	forms := []Formulation{}
	at := map[uuid.UUID]int{}
	for _, row := range rows {
		if _, found := at[row.FormulationVersionID]; !found {
			at[row.FormulationVersionID] = len(forms)
			forms = append(forms, Formulation{VersionID: row.FormulationVersionID})
		}
	}
	if err := attachIngredients(tx, forms); err != nil {
		return nil, err
	}
	for i := range rows {
		ingredients := forms[at[rows[i].FormulationVersionID]].Ingredients
		rows[i].Ingredients = make([]stockproduct.CatalogueIngredient, len(ingredients))
		for j, in := range ingredients {
			rows[i].Ingredients[j] = stockproduct.CatalogueIngredient{MoleculeID: in.MoleculeID, InnName: in.INNName,
				StrengthValue: in.StrengthValue, StrengthUnit: in.StrengthUnit, PerValue: in.PerValue, PerUnit: in.PerUnit}
		}
	}
	return rows, nil
}

type catalogueSearchPlan struct {
	key, mode string
	barcode   bool
}

func prepareCatalogueSearch(in stockproduct.CatalogueSearch) (catalogueSearchPlan, error) {
	key := searchKey(in.Q)
	mode := "prefix"
	if in.Matching != nil {
		mode = *in.Matching
	}
	barcode := validGTIN(strings.TrimSpace(in.Q))
	letters := 0
	for _, r := range key {
		if r >= 'a' && r <= 'z' {
			letters++
		}
	}
	if len(in.Q) > 200 || len(key) < 2 || !validCatalogueFilters(in) || (mode != "prefix" && mode != "similar") || (mode == "similar" && !barcode && letters < 3) {
		return catalogueSearchPlan{}, stockproduct.ErrInvalidSearch
	}
	return catalogueSearchPlan{key: key, mode: mode, barcode: barcode}, nil
}

func (g stockProductGuard) SearchCatalogue(ctx context.Context, in stockproduct.CatalogueSearch) (stockproduct.CatalogueSearchResult, error) {
	plan, err := prepareCatalogueSearch(in)
	if err != nil {
		return stockproduct.CatalogueSearchResult{}, err
	}
	if g.db == nil {
		return stockproduct.CatalogueSearchResult{}, stockproduct.ErrUnavailable
	}
	var result stockproduct.CatalogueSearchResult
	err = g.db.WithSystem(ctx, func(tx *gorm.DB) error { var err error; result, err = searchCatalogue(tx, in, plan); return err })
	if err != nil {
		return stockproduct.CatalogueSearchResult{}, stockproduct.ErrUnavailable
	}
	return result, nil
}

func searchCatalogue(tx *gorm.DB, in stockproduct.CatalogueSearch, plan catalogueSearchPlan) (stockproduct.CatalogueSearchResult, error) {
	key, mode, barcode := plan.key, plan.mode, plan.barcode
	result := stockproduct.CatalogueSearchResult{Matching: mode, Data: []stockproduct.CatalogueProduct{}}
	if barcode {
		result.Matching = "gtin"
	}

	similar := mode == "similar" && !barcode
	if similar {
		if err := tx.Exec(`SELECT set_config('pg_trgm.similarity_threshold','0.4',true)`).Error; err != nil {
			return stockproduct.CatalogueSearchResult{}, err
		}
	}
	brandCandidate, brandArgs := catalogueNameMatch("search_key", key, similar)
	moleculeCandidate, moleculeArgs := catalogueNameMatch("m.search_key", key, similar)
	brandTable, moleculeTable, moleculeID := "drugmaster_product_versions", "drugmaster_molecules", "m.id"
	if similar {
		brandTable, moleculeTable, moleculeID = "drugmaster_published_product_search", "drugmaster_published_molecule_search", "m.molecule_id"
	}
	predicate := `WHERE p.status='active' AND p.product_id IN (
 SELECT product_id FROM ` + brandTable + ` WHERE ` + brandCandidate + `
 UNION SELECT dp.id FROM drugmaster_products dp WHERE dp.formulation_id IN (
 SELECT v.formulation_id FROM ` + moleculeTable + ` m JOIN drugmaster_formulation_ingredients i ON i.molecule_id=` + moleculeID + `
 JOIN drugmaster_formulation_versions v ON v.id=i.version_id WHERE ` + moleculeCandidate + `))`
	args := append(brandArgs, moleculeArgs...)
	if barcode {
		predicate = `WHERE p.status='active' AND p.product_id IN (SELECT product_id FROM drugmaster_product_versions WHERE gtin=?) AND p.gtin=?`
		args = []any{gtin14(strings.TrimSpace(in.Q)), gtin14(strings.TrimSpace(in.Q))}
	}
	if in.Form != nil {
		predicate += ` AND f.dose_form=?`
		args = append(args, *in.Form)
	}
	if !barcode || in.StrengthValue != nil {
		brand, ba := catalogueNameMatch("p.search_key", key, similar)
		molecule, ma := catalogueNameMatch("m.search_key", key, similar)
		ingredient := `SELECT 1 FROM drugmaster_formulation_ingredients i JOIN drugmaster_molecules m ON m.id=i.molecule_id WHERE i.version_id=f.id`
		if in.StrengthValue == nil {
			predicate += ` AND (` + brand + ` OR EXISTS (` + ingredient + ` AND ` + molecule + `))`
			args = append(args, ba...)
			args = append(args, ma...)
		} else {
			predicate += ` AND EXISTS (` + ingredient + ` AND i.strength_value=?::numeric AND i.strength_unit=?`
			args = append(args, canonicalDecimal(*in.StrengthValue), *in.StrengthUnit)
			if !barcode {
				predicate += ` AND (` + brand + ` OR ` + molecule + `)`
				args = append(args, ba...)
				args = append(args, ma...)
			}
			if in.PerValue == nil {
				predicate += ` AND i.per_value IS NULL AND i.per_unit IS NULL`
			} else {
				predicate += ` AND i.per_value=?::numeric AND i.per_unit=?`
				args = append(args, canonicalDecimal(*in.PerValue), *in.PerUnit)
			}
			predicate += `)`
		}
	}
	if similar {
		brandPrefix, ba := catalogueNameMatch("p.search_key", key, false)
		moleculePrefix, ma := catalogueNameMatch("m.search_key", key, false)
		predicate += ` ORDER BY CASE WHEN ` + brandPrefix + ` OR EXISTS (SELECT 1 FROM drugmaster_formulation_ingredients i JOIN drugmaster_molecules m ON m.id=i.molecule_id WHERE i.version_id=f.id AND ` + moleculePrefix + `) THEN 0 ELSE 1 END,
 GREATEST(public.similarity(p.search_key,?),COALESCE((SELECT max(public.similarity(m.search_key,?)) FROM drugmaster_formulation_ingredients i JOIN drugmaster_molecules m ON m.id=i.molecule_id WHERE i.version_id=f.id),0)) DESC,p.brand_name,p.manufacturer,p.version_id`
		args = append(args, ba...)
		args = append(args, ma...)
		args = append(args, key, key)
	} else {
		predicate += ` ORDER BY p.brand_name,p.manufacturer,p.version_id`
	}
	rows, err := catalogueProducts(tx, predicate, args...)
	if err != nil {
		return stockproduct.CatalogueSearchResult{}, err
	}
	result.Truncated = len(rows) > 20
	if result.Truncated {
		rows = rows[:20]
	}
	result.Data = rows
	return result, nil
}

func catalogueNameMatch(column, key string, similar bool) (string, []any) {
	predicate := `(` + column + ` ~>=~ ? AND ` + column + ` ~<~ ?)`
	args := []any{key, upperBound(key)}
	if similar {
		predicate = `(` + predicate + ` OR ` + column + ` OPERATOR(public.%) ?)`
		args = append(args, key)
	}
	return predicate, args
}

func validCatalogueFilters(in stockproduct.CatalogueSearch) bool {
	if in.Form != nil && !doseForms[*in.Form] {
		return false
	}
	if (in.StrengthValue == nil) != (in.StrengthUnit == nil) || (in.PerValue == nil) != (in.PerUnit == nil) {
		return false
	}
	if in.StrengthValue == nil {
		return in.PerValue == nil
	}
	if !positiveDecimal(*in.StrengthValue) || !strengthUnits[*in.StrengthUnit] {
		return false
	}
	return in.PerValue == nil || positiveDecimal(*in.PerValue) && perUnits[*in.PerUnit]
}

func (g stockProductGuard) WithCatalogueProduct(ctx context.Context, version uuid.UUID, action func(context.Context, stockproduct.CatalogueProduct) error) error {
	if version == uuid.Nil {
		return stockproduct.ErrIneligible
	}
	if g.db == nil || action == nil {
		return stockproduct.ErrUnavailable
	}
	return g.db.WithSystem(ctx, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock_shared(?)`, publicationLock).Error; err != nil {
			return stockproduct.ErrUnavailable
		}
		rows, err := catalogueProducts(tx, `WHERE p.version_id=? AND p.status='active'`, version)
		if err != nil {
			return stockproduct.ErrUnavailable
		}
		if len(rows) != 1 {
			return stockproduct.ErrIneligible
		}
		return action(ctx, rows[0])
	})
}
