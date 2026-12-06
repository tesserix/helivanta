package pharmacy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type catalogueTemplateRecord struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	OutletID     uuid.UUID
	TemplateID   uuid.UUID
	Version      int64
	ActorSubject string
	RequestHash  string
	Snapshot     json.RawMessage `gorm:"type:jsonb"`
	Sources      json.RawMessage `gorm:"type:jsonb"`
}

func (catalogueTemplateRecord) TableName() string { return "pharmacy_catalogue_template_revisions" }

var errCatalogueTemplateConflict = errors.New("catalogue template revision conflict")
var errCatalogueTemplateUnavailable = errors.New("template projection is unavailable")
var errCatalogueTemplateBackdated = errors.New("template effective date must not precede the outlet current date")

func catalogueTemplateScope(c *gin.Context) (authn.Principal, uuid.UUID, bool) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return p, outlet, false
	}
	expected := c.Request.Header.Values("X-Helivanta-Expected-Subject")
	if len(expected) > 0 && (len(expected) != 1 || expected[0] != p.Subject) {
		respond.Error(c, 409, "session_changed", "Your account changed. Reopen the template workspace before continuing.")
		return p, uuid.Nil, false
	}
	return p, outlet, true
}

func catalogueTemplateID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || id.Version() != 7 || id.Variant() != uuid.RFC4122 || id.String() != raw {
		return uuid.Nil, errCatalogueTemplateConflict
	}
	return id, nil
}

func catalogueTemplateIDs(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	id, err := catalogueTemplateID(c.Param("template"))
	command, commandErr := catalogueTemplateID(c.Param("command"))
	if err != nil || commandErr != nil {
		respond.NotFound(c, "catalogue template revision")
		return uuid.Nil, uuid.Nil, false
	}
	return id, command, true
}

type catalogueTemplateReceiptRow struct {
	CatalogueTemplateRevision
	recordedAt time.Time
	pageID     uuid.UUID
}

func (r catalogueTemplateReceiptRow) PageKey() (time.Time, uuid.UUID) {
	return r.recordedAt, r.pageID
}

func (h *catalogueHandlers) listCatalogueTemplateRevisions(c *gin.Context, params pagination.Params) ([]catalogueTemplateReceiptRow, error) {
	p, outlet, ok := catalogueTemplateScope(c)
	if !ok {
		return nil, nil
	}
	id, err := catalogueTemplateID(c.Param("template"))
	if err != nil {
		respond.NotFound(c, "catalogue template")
		return nil, nil
	}
	var out []catalogueTemplateReceiptRow
	err = h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		scope := func(q *gorm.DB) *gorm.DB {
			return q.Table("pharmacy_catalogue_template_revisions").Where("tenant_id=? AND outlet_id=? AND template_id=?", p.TenantID, outlet, id)
		}
		var exists struct{ ID uuid.UUID }
		if err := scope(tx).Select("id").Take(&exists).Error; err != nil {
			return err
		}
		var rows []struct {
			ID        uuid.UUID
			CreatedAt time.Time
			Snapshot  json.RawMessage
		}
		if err := tenantdb.ApplyKeyset(scope(tx), params).Select("id,created_at,snapshot").Find(&rows).Error; err != nil {
			return err
		}
		out = make([]catalogueTemplateReceiptRow, len(rows))
		for i, row := range rows {
			if err := json.Unmarshal(row.Snapshot, &out[i].CatalogueTemplateRevision); err != nil {
				return err
			}
			out[i].recordedAt = row.CreatedAt
			out[i].pageID = row.ID
		}
		return nil
	})
	if err != nil {
		catalogueTemplateError(c, err)
	}
	return out, nil
}

func catalogueTemplateError(c *gin.Context, err error) {
	if errors.Is(err, errCatalogueTemplateUnavailable) {
		respond.Error(c, 503, "template_unavailable", "Template configuration is temporarily unavailable.")
		return
	}
	if errors.Is(err, errCatalogueTemplateBackdated) {
		respond.BadRequest(c, err)
		return
	}
	var pg *pgconn.PgError
	if errors.Is(err, errCatalogueTemplateConflict) || errors.As(err, &pg) && pg.Code == "23505" {
		respond.Error(c, 409, "catalogue_template_conflict", "Recover the original command or refresh the template before saving.")
		return
	}
	drugCatalogueError(c, err)
}

func (h *catalogueHandlers) getCatalogueTemplateRevision(c *gin.Context) {
	p, outlet, ok := catalogueTemplateScope(c)
	if !ok {
		return
	}
	id, command, ok := catalogueTemplateIDs(c)
	if !ok {
		return
	}
	var row catalogueTemplateRecord
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		return tx.Where("tenant_id=? AND outlet_id=? AND template_id=? AND id=?", p.TenantID, outlet, id, command).Take(&row).Error
	})
	if err != nil {
		catalogueTemplateError(c, err)
		return
	}
	var receipt CatalogueTemplateRevision
	if err := json.Unmarshal(row.Snapshot, &receipt); err != nil {
		catalogueTemplateError(c, err)
		return
	}
	respond.OK(c, receipt)
}

func (h *catalogueHandlers) putCatalogueTemplateRevision(c *gin.Context) {
	p, outlet, ok := catalogueTemplateScope(c)
	if !ok {
		return
	}
	id, command, ok := catalogueTemplateIDs(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	if err := h.transaction(ctx, p, outlet, true, func(*gorm.DB) error { return nil }); err != nil {
		catalogueTemplateError(c, err)
		return
	}
	var in CatalogueTemplateInput
	if !decodeCatalogueWithin(c, &in, 65536) {
		return
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		catalogueTemplateError(c, err)
		return
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	var receipt CatalogueTemplateRevision
	err = h.db.WithGuardedTenantCommand(ctx, p.TenantID, time.Now().Add(30*time.Second), func(tx *gorm.DB) error {
		level, err := outletAccess(tx, p, outlet, currentPharmacy(ctx), true)
		if err != nil {
			return err
		}
		if level != "editor" {
			return gorm.ErrRecordNotFound
		}
		return nil
	}, func(commandCtx context.Context) error {
		return h.db.WithTenantCommand(commandCtx, p.TenantID, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "catalogue-template:"+p.TenantID+":"+outlet.String()+":"+id.String()).Error; err != nil {
				return err
			}
			var prior catalogueTemplateRecord
			err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, command).Take(&prior).Error
			if err == nil {
				if prior.TemplateID != id || prior.RequestHash != hash || prior.ActorSubject != p.Subject {
					return errCatalogueTemplateConflict
				}
				// Recover committed outcomes before consulting today's item/source state.
				return json.Unmarshal(prior.Snapshot, &receipt)
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			var latest int64
			if err := tx.Model(&catalogueTemplateRecord{}).Select("COALESCE(max(version),0)").Where("tenant_id=? AND outlet_id=? AND template_id=?", p.TenantID, outlet, id).Scan(&latest).Error; err != nil {
				return err
			}
			if latest != *in.ExpectedVersion {
				return errCatalogueTemplateConflict
			}
			today, err := outletLocalDate(tx, p.TenantID, outlet)
			if err != nil {
				return err
			}
			if in.EffectiveFrom < today {
				return errCatalogueTemplateBackdated
			}
			return h.withCatalogueTemplateSources(commandCtx, tx, p, outlet, in.Lines, func(sources []json.RawMessage) error {
				receipt = CatalogueTemplateRevision{ID: command, OutletID: outlet, TemplateID: id, Version: latest + 1,
					Name: in.Name, State: in.State, SurgeryKit: *in.SurgeryKit, EffectiveFrom: in.EffectiveFrom,
					Reason: in.Reason, Lines: in.Lines, ActorSubject: p.Subject, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
				snapshot, err := json.Marshal(receipt)
				if err != nil {
					return err
				}
				facts, err := json.Marshal(sources)
				if err != nil {
					return err
				}
				return tx.Create(&catalogueTemplateRecord{ID: command, TenantID: uuid.MustParse(p.TenantID), OutletID: outlet,
					TemplateID: id, Version: receipt.Version, ActorSubject: p.Subject, RequestHash: hash, Snapshot: snapshot, Sources: facts}).Error
			})
		})
	})
	if err != nil {
		catalogueTemplateError(c, err)
		return
	}
	respond.OK(c, receipt)
}

func (h *catalogueHandlers) withCatalogueTemplateSources(ctx context.Context, tx *gorm.DB, p authn.Principal, outlet uuid.UUID, lines []CatalogueTemplateLineInput, action func([]json.RawMessage) error) error {
	sources := make([]json.RawMessage, len(lines))
	var genericVersions []uuid.UUID
	positions := make(map[uuid.UUID][]int)
	var references []stockproduct.CatalogueProduct
	for i, line := range lines {
		if line.Kind == "generic" {
			version := *line.FormulationVersionID
			if len(positions[version]) == 0 {
				genericVersions = append(genericVersions, version)
			}
			positions[version] = append(positions[version], i)
			continue
		}
		var product catalogueProduct
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select(productColumns).
			Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, *line.ProductID).Take(&product).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return stockproduct.ErrIneligible
			}
			return err
		}
		if product.Version != *line.ProductVersion || product.Status != "active" || product.UnitOfIssue != line.UnitOfIssue {
			return stockproduct.ErrIneligible
		}
		encoded, err := json.Marshal(product)
		if err != nil {
			return err
		}
		sources[i] = encoded
		if product.DrugMaster != nil {
			references = append(references, *product.DrugMaster)
		}
	}
	var verifyReferences func(context.Context, int) error
	verifyReferences = func(frame context.Context, at int) error {
		if at == len(references) {
			return action(sources)
		}
		guard, ok := h.drugCatalogue.(stockproduct.CommandGuard)
		if !ok {
			return stockproduct.ErrUnavailable
		}
		wanted := references[at]
		return guard.WithCurrentStockProductInCommand(frame, p.TenantID, wanted.VersionID, func(next context.Context, current stockproduct.Reference) error {
			if current.FormulationVersionID != wanted.FormulationVersionID {
				return stockproduct.ErrIneligible
			}
			return verifyReferences(next, at+1)
		})
	}
	if len(genericVersions) == 0 {
		return verifyReferences(ctx, 0)
	}
	source, ok := h.drugCatalogue.(stockproduct.FormulationSource)
	if !ok {
		return stockproduct.ErrUnavailable
	}
	return source.WithCurrentFormulationsInCommand(ctx, p.TenantID, genericVersions, func(frame context.Context, forms []stockproduct.CatalogueFormulation) error {
		if len(forms) != len(genericVersions) {
			return stockproduct.ErrUnavailable
		}
		for i, form := range forms {
			if form.VersionID != genericVersions[i] {
				return stockproduct.ErrUnavailable
			}
			encoded, err := json.Marshal(form)
			if err != nil {
				return err
			}
			for _, at := range positions[form.VersionID] {
				if form.FormulationID != *lines[at].FormulationID {
					return stockproduct.ErrIneligible
				}
				sources[at] = encoded
			}
		}
		return verifyReferences(frame, 0)
	})
}

func (h *catalogueHandlers) listCatalogueTemplates(c *gin.Context, params pagination.Params) ([]catalogueTemplateReceiptRow, error) {
	p, outlet, ok := catalogueTemplateScope(c)
	if !ok {
		return nil, nil
	}
	var out []catalogueTemplateReceiptRow
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var heads []struct {
			ID        uuid.UUID
			Version   int64
			CreatedAt time.Time
		}
		q := tx.Table("pharmacy_catalogue_template_heads").Where("tenant_id=? AND outlet_id=?", p.TenantID, outlet)
		if err := tenantdb.ApplyKeyset(q, params).Select("id,version,created_at").Find(&heads).Error; err != nil {
			return err
		}
		out = make([]catalogueTemplateReceiptRow, len(heads))
		if len(heads) == 0 {
			return nil
		}
		pairs := make([][]any, len(heads))
		for i, head := range heads {
			pairs[i] = []any{head.ID, head.Version}
		}
		var rows []catalogueTemplateRecord
		if err := tx.Select("template_id,version,snapshot").Where("tenant_id=? AND outlet_id=?", p.TenantID, outlet).
			Where("(template_id,version) IN ?", pairs).Limit(len(heads)).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(heads) {
			return errCatalogueTemplateUnavailable
		}
		byTemplate := make(map[uuid.UUID]catalogueTemplateRecord, len(rows))
		for _, row := range rows {
			byTemplate[row.TemplateID] = row
		}
		for i, head := range heads {
			row, exists := byTemplate[head.ID]
			if !exists || row.Version != head.Version {
				return errCatalogueTemplateUnavailable
			}
			if err := json.Unmarshal(row.Snapshot, &out[i].CatalogueTemplateRevision); err != nil {
				return err
			}
			out[i].recordedAt = head.CreatedAt
			out[i].pageID = head.ID
		}
		return nil
	})
	if err != nil {
		catalogueTemplateError(c, err)
	}
	return out, nil
}
