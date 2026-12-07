package pharmacy

import (
	"slices"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tesserix/helivanta/pkg/authn"
)

func cataloguePreviewMapping(tx *gorm.DB, p authn.Principal, outlet, pharmacy uuid.UUID, source catalogueImportBatch, input CatalogueImportPreviewInput, lock bool) (result error) {
	reference := input.MappingProfile
	if reference == nil {
		return nil
	}
	if reference.OutletID != outlet {
		// RLS exposes one outlet at a time; restore target write authority even
		// when the independently authorized origin read fails.
		defer func() {
			level, err := outletAccess(tx, p, outlet, pharmacy, lock)
			if err != nil {
				result = err
			} else if level != "editor" {
				result = gorm.ErrRecordNotFound
			}
		}()
		if _, err := outletAccess(tx, p, reference.OutletID, pharmacy, lock); err != nil {
			return err
		}
	}
	var head struct{ Version int64 }
	query := tx.Table("pharmacy_catalogue_import_mapping_heads").Select("version").Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, reference.OutletID, reference.ProfileID)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "SHARE"})
	}
	if err := query.Take(&head).Error; err != nil {
		return err
	}
	if head.Version != reference.Version {
		return errCatalogueImportConflict
	}
	var row catalogueMappingRecord
	if err := tx.Select(catalogueMappingColumns).Where("tenant_id=? AND outlet_id=? AND profile_id=? AND id=? AND version=?", p.TenantID, reference.OutletID, reference.ProfileID, reference.RevisionID, reference.Version).Take(&row).Error; err != nil {
		return err
	}
	profile, err := catalogueMappingReceipt(row)
	if err != nil {
		return err
	}
	if profile.State != "active" || profile.ContentType != source.ContentType || !slices.Equal(profile.Columns, input.Columns) {
		return errCatalogueImportConflict
	}
	return auditCatalogueMappingRead(tx, p, row.ID)
}
