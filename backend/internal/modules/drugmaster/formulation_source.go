package drugmaster

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"gorm.io/gorm"
)

func (g stockProductGuard) WithCurrentFormulationsInCommand(ctx context.Context, tenant string, versions []uuid.UUID, action func(context.Context, []stockproduct.CatalogueFormulation) error) error {
	if ctx == nil || g.db == nil || !g.db.GuardedCommandActive(ctx) || action == nil {
		return stockproduct.ErrUnavailable
	}
	if len(versions) == 0 || len(versions) > stockproduct.CatalogueBatchLimit {
		return stockproduct.ErrIneligible
	}
	ids := slices.Clone(versions)
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if id.Version() != 7 || id.Variant() != uuid.RFC4122 || seen[id] {
			return stockproduct.ErrIneligible
		}
		seen[id] = true
	}
	var consumerErr error
	err := g.db.WithTenantCommand(ctx, tenant, func(command *gorm.DB) error {
		// The owner transaction retains publication exclusion beyond this source callback.
		if err := command.Exec(`SELECT pg_advisory_xact_lock_shared(?)`, publicationLock).Error; err != nil {
			return stockproduct.ErrUnavailable
		}
		return g.db.WithRetainedSystemFrame(ctx, func(frame context.Context, tx *gorm.DB) error {
			var forms []Formulation
			if err := tx.Raw(`SELECT `+formulationColumns+` FROM (
 SELECT DISTINCT formulation_id FROM drugmaster_formulation_versions WHERE id IN ?
) owners JOIN LATERAL (
 SELECT x.* FROM drugmaster_formulation_versions x JOIN drugmaster_releases r ON r.id=x.release_id
 WHERE x.formulation_id=owners.formulation_id AND x.valid_from<=`+todayIST+`
 ORDER BY x.valid_from DESC,r.sequence DESC LIMIT 1
) v ON true WHERE v.id IN ? LIMIT ?`, ids, ids, stockproduct.CatalogueBatchLimit).Scan(&forms).Error; err != nil {
				return stockproduct.ErrUnavailable
			}
			if len(forms) != len(ids) {
				return stockproduct.ErrIneligible
			}
			if err := attachIngredients(tx, forms); err != nil {
				return stockproduct.ErrUnavailable
			}
			byVersion := make(map[uuid.UUID]stockproduct.CatalogueFormulation, len(forms))
			for _, form := range forms {
				row := stockproduct.CatalogueFormulation{
					FormulationID: form.FormulationID, VersionID: form.VersionID, ValidFrom: form.ValidFrom,
					Label: form.Label, DoseForm: form.DoseForm, Route: form.Route,
					RegulatoryClass: form.RegulatoryClass, Ndps: form.NDPS,
					Ingredients: make([]stockproduct.CatalogueIngredient, len(form.Ingredients)),
				}
				for i, in := range form.Ingredients {
					row.Ingredients[i] = stockproduct.CatalogueIngredient{MoleculeID: in.MoleculeID, InnName: in.INNName,
						StrengthValue: in.StrengthValue, StrengthUnit: in.StrengthUnit, PerValue: in.PerValue, PerUnit: in.PerUnit}
				}
				byVersion[form.VersionID] = row
			}
			ordered := make([]stockproduct.CatalogueFormulation, len(ids))
			for i, id := range ids {
				row, ok := byVersion[id]
				if !ok {
					return stockproduct.ErrIneligible
				}
				ordered[i] = row
			}
			consumerErr = action(frame, ordered)
			return consumerErr
		})
	})
	if err != nil && consumerErr == nil && !errors.Is(err, stockproduct.ErrIneligible) && !errors.Is(err, stockproduct.ErrUnavailable) {
		return errors.Join(stockproduct.ErrUnavailable, err)
	}
	return err
}
