package pharmacy

import (
	"slices"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tesserix/helivanta/pkg/authn"
)

func cataloguePreviewMapping(tx *gorm.DB, p authn.Principal, outlet uuid.UUID, source catalogueImportBatch, input CatalogueImportPreviewInput, lock bool) error {
	reference := input.MappingProfile
	if reference == nil {
		return nil
	}
	if reference.OutletID != outlet {
		return gorm.ErrRecordNotFound
	}
	var head struct{ Version int64 }
	query := tx.Table("pharmacy_catalogue_import_mapping_heads").Select("version").Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, reference.ProfileID)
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
	if err := tx.Select(catalogueMappingColumns).Where("tenant_id=? AND outlet_id=? AND profile_id=? AND id=? AND version=?", p.TenantID, outlet, reference.ProfileID, reference.RevisionID, reference.Version).Take(&row).Error; err != nil {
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
