package pharmacy

import (
	"context"
	"errors"

	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func requirePharmacyEvidenceWorker(ctx context.Context, db *tenantdb.DB) error {
	var authorized bool
	err := db.WithSystem(ctx, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT current_user='helivanta_pharmacy_evidence_worker' AND NOT rolsuper AND NOT rolbypassrls AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolinherit AND NOT EXISTS(SELECT 1 FROM pg_auth_members m WHERE m.member=pg_roles.oid) FROM pg_roles WHERE rolname=current_user`).Scan(&authorized).Error
	})
	if err != nil || !authorized {
		return errors.New("pharmacy evidence worker database identity is not authorized")
	}
	return nil
}
