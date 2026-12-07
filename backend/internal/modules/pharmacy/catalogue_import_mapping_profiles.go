package pharmacy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
)

const catalogueMappingColumns = "id,tenant_id,outlet_id,profile_id,expected_version,version,actor_subject,request_hash,snapshot,created_at"

type catalogueMappingRecord struct {
	ID, TenantID, OutletID, ProfileID uuid.UUID
	ExpectedVersion, Version          int64
	ActorSubject, RequestHash         string
	Snapshot                          json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                         time.Time       `gorm:"autoCreateTime:false"`
}

func (catalogueMappingRecord) TableName() string {
	return "pharmacy_catalogue_import_mapping_revisions"
}

var errCatalogueMappingConflict = errors.New("catalogue mapping revision conflict")
var errCatalogueMappingUnavailable = errors.New("catalogue mapping unavailable")

func catalogueMappingError(c *gin.Context, err error) {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		respond.NotFound(c, "catalogue mapping")
	case errors.Is(err, errCatalogueMappingConflict) || errors.As(err, &pg) && pg.Code == "23505" && (pg.ConstraintName == "pharmacy_catalogue_import_mapping_revisions_pkey" || pg.ConstraintName == "pharmacy_catalogue_mapping_version"):
		respond.Error(c, 409, "catalogue_mapping_conflict", "Recover the original mapping revision or refresh its current version.")
	default:
		respond.Error(c, 503, "catalogue_mapping_unavailable", "Reusable catalogue mappings are temporarily unavailable.")
	}
}
func catalogueMappingIDs(c *gin.Context, commandRequired bool) (uuid.UUID, uuid.UUID, bool) {
	profile, err := catalogueTemplateID(c.Param("profile"))
	if err != nil {
		respond.NotFound(c, "catalogue mapping")
		return uuid.Nil, uuid.Nil, false
	}
	if !commandRequired {
		return profile, uuid.Nil, true
	}
	command, err := catalogueTemplateID(c.Param("command"))
	if err != nil {
		respond.NotFound(c, "catalogue mapping revision")
		return uuid.Nil, uuid.Nil, false
	}
	return profile, command, true
}
func catalogueMappingHash(input CatalogueImportMappingInput) (string, error) {
	encoded, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:]), nil
}
func catalogueMappingReceipt(row catalogueMappingRecord) (CatalogueImportMappingRevision, error) {
	var receipt CatalogueImportMappingRevision
	if json.Unmarshal(row.Snapshot, &receipt) != nil || receipt.ID != row.ID || receipt.ProfileID != row.ProfileID || receipt.OutletID != row.OutletID || receipt.Version != row.Version || receipt.ActorSubject != row.ActorSubject || receipt.CreatedAt != row.CreatedAt.UTC().Format(time.RFC3339Nano) {
		return receipt, errCatalogueMappingUnavailable
	}
	input := CatalogueImportMappingInput{ExpectedVersion: row.ExpectedVersion, Name: receipt.Name, State: receipt.State, ContentType: receipt.ContentType, Columns: receipt.Columns, Reason: receipt.Reason}
	hash, err := catalogueMappingHash(input)
	if !validCatalogueMappingInput(input) || err != nil || hash != row.RequestHash || receipt.Version != input.ExpectedVersion+1 {
		return receipt, errCatalogueMappingUnavailable
	}
	return receipt, nil
}
func auditCatalogueMappingRead(tx *gorm.DB, p authn.Principal, id uuid.UUID) error {
	return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'catalogue_import_mapping_read','pharmacy_catalogue_import_mapping_revisions',?)`, p.TenantID, p.Subject, id).Error
}

func (h *catalogueImportHandlers) putMappingRevision(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	profile, command, ok := catalogueMappingIDs(c, true)
	if !ok {
		return
	}
	if err := h.transaction(c.Request.Context(), p, outlet, true, func(*gorm.DB) error { return nil }); err != nil {
		catalogueMappingError(c, err)
		return
	}
	var input CatalogueImportMappingInput
	if !decodeCatalogueWithin(c, &input, 65536) {
		return
	}
	hash, err := catalogueMappingHash(input)
	if err != nil {
		catalogueMappingError(c, err)
		return
	}
	var receipt CatalogueImportMappingRevision
	created := false
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		for _, key := range []string{"catalogue-mapping-command:" + p.TenantID + ":" + outlet.String() + ":" + command.String(), "catalogue-mapping-profile:" + p.TenantID + ":" + outlet.String() + ":" + profile.String()} {
			if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, key).Error; err != nil {
				return err
			}
		}
		var prior catalogueMappingRecord
		err := tx.Select(catalogueMappingColumns).Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, command).Take(&prior).Error
		if err == nil {
			if prior.ProfileID != profile || prior.RequestHash != hash || prior.ActorSubject != p.Subject {
				return errCatalogueMappingConflict
			}
			receipt, err = catalogueMappingReceipt(prior)
			if err != nil {
				return err
			}
			return auditCatalogueMappingRead(tx, p, prior.ID)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var head struct{ Version int64 }
		err = tx.Table("pharmacy_catalogue_import_mapping_heads").Select("version").Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, profile).Take(&head).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if head.Version != input.ExpectedVersion {
			return errCatalogueMappingConflict
		}
		var now time.Time
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
			return err
		}
		receipt = CatalogueImportMappingRevision{ID: command, ProfileID: profile, OutletID: outlet, Version: input.ExpectedVersion + 1, Name: input.Name, State: input.State, ContentType: input.ContentType, Columns: input.Columns, Reason: input.Reason, ActorSubject: p.Subject, CreatedAt: now.UTC().Format(time.RFC3339Nano)}
		snapshot, err := json.Marshal(receipt)
		if err != nil {
			return err
		}
		tenant, err := uuid.Parse(p.TenantID)
		if err != nil {
			return errCatalogueMappingUnavailable
		}
		row := catalogueMappingRecord{ID: command, TenantID: tenant, OutletID: outlet, ProfileID: profile, ExpectedVersion: input.ExpectedVersion, Version: receipt.Version, ActorSubject: p.Subject, RequestHash: hash, Snapshot: snapshot, CreatedAt: now}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		catalogueMappingError(c, err)
		return
	}
	if created {
		c.JSON(201, receipt)
	} else {
		respond.OK(c, receipt)
	}
}

func (h *catalogueImportHandlers) getMappingRevision(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	profile, command, ok := catalogueMappingIDs(c, true)
	if !ok {
		return
	}
	if c.Request.URL.RawQuery != "" {
		respond.Error(c, 400, "invalid_query", "Mapping revision reads do not accept selectors.")
		return
	}
	var receipt CatalogueImportMappingRevision
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var row catalogueMappingRecord
		if err := tx.Select(catalogueMappingColumns).Where("tenant_id=? AND outlet_id=? AND profile_id=? AND id=?", p.TenantID, outlet, profile, command).Take(&row).Error; err != nil {
			return err
		}
		var err error
		receipt, err = catalogueMappingReceipt(row)
		if err != nil {
			return err
		}
		return auditCatalogueMappingRead(tx, p, row.ID)
	})
	if err != nil {
		catalogueMappingError(c, err)
		return
	}
	respond.OK(c, receipt)
}
