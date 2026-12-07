package drugmaster

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"gorm.io/gorm"
)

func (g stockProductGuard) WithCatalogueProducts(ctx context.Context, versions []uuid.UUID, action func(context.Context, []stockproduct.CatalogueProduct) error) error {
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
	if g.db == nil || action == nil {
		return stockproduct.ErrUnavailable
	}
	var consumerErr error
	err := g.db.WithRetainedSystemFrame(ctx, func(frame context.Context, tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock_shared(?)`, publicationLock).Error; err != nil {
			return stockproduct.ErrUnavailable
		}
		rows, err := catalogueProductsWithLimit(tx, stockproduct.CatalogueBatchLimit, `
WHERE p.product_id IN (SELECT product_id FROM drugmaster_product_versions WHERE id IN ?)
  AND p.version_id IN ? AND p.status='active'`, ids, ids)
		if err != nil {
			return stockproduct.ErrUnavailable
		}
		if len(rows) != len(ids) {
			return stockproduct.ErrIneligible
		}
		byVersion := make(map[uuid.UUID]stockproduct.CatalogueProduct, len(rows))
		for _, row := range rows {
			byVersion[row.VersionID] = row
		}
		if len(byVersion) != len(rows) {
			return stockproduct.ErrUnavailable
		}
		ordered := make([]stockproduct.CatalogueProduct, len(ids))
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
	if err != nil && consumerErr == nil && !errors.Is(err, stockproduct.ErrIneligible) && !errors.Is(err, stockproduct.ErrUnavailable) {
		return errors.Join(stockproduct.ErrUnavailable, err)
	}
	return err
}
