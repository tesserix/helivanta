package pharmacy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type reorderLevelRequest reorderLevelInput

// UnmarshalJSON distinguishes an explicit disable from an accidentally omitted level.
func (in *reorderLevelRequest) UnmarshalJSON(data []byte) error {
	type wire reorderLevelRequest
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if _, ok := fields["minimum_units"]; !ok {
		return errors.New("minimum_units must be explicit")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode((*wire)(in))
}

type reorderLevel struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	OutletID        uuid.UUID
	ProductID       uuid.UUID
	MinimumUnits    *int64
	ExpectedVersion int64
	ProductVersion  int64
	Version         int64
	UnitOfIssue     string
	ActorSubject    string
	CreatedAt       time.Time
}

func (reorderLevel) TableName() string { return "pharmacy_reorder_levels" }
func (r reorderLevel) receipt() ReorderLevelReceipt {
	return ReorderLevelReceipt{ID: r.ID, OutletID: r.OutletID, ProductID: r.ProductID, Version: r.Version, UnitOfIssue: r.UnitOfIssue, RecordedAt: r.CreatedAt.UTC().Format(time.RFC3339Nano),
		reorderLevelInput: reorderLevelInput{MinimumUnits: r.MinimumUnits, ExpectedVersion: &r.ExpectedVersion, ProductVersion: &r.ProductVersion}}
}

func reorderRoutes(s *platform.Router, h *catalogueHandlers) {
	s.GET("/catalogue/products/:id/reorder-level", PermStockRead, h.getReorderLevel)
	s.GET("/catalogue/products/:id/reorder-levels/:command", PermStockRead, h.getReorderReceipt)
	s.PUT("/catalogue/products/:id/reorder-levels/:command", PermCatalogueWrite, h.putReorderLevel)
	platform.ListRoute(s, "/stock/low-products", PermStockRead, h.listLowStock)
	platform.ListRoute(s, "/catalogue/reorder-products", PermStockRead, h.listReorderProducts)
	s.GET("/catalogue/reorder-products/:id", PermStockRead, h.getReorderProduct)
	s.GET("/catalogue/reorder-products/:id/consumption", PermStockRead, h.getConsumptionEvidence)
	s.GET("/stock/low-products/overview", PermStockRead, h.getLowStockOverview)
}

func (h *catalogueHandlers) getReorderLevel(c *gin.Context)   { h.readReorderLevel(c, false) }
func (h *catalogueHandlers) getReorderReceipt(c *gin.Context) { h.readReorderLevel(c, true) }
func (h *catalogueHandlers) readReorderLevel(c *gin.Context, receipt bool) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	product, ok := catalogueID(c)
	if !ok {
		return
	}
	var command uuid.UUID
	if receipt {
		var err error
		command, err = uuid.Parse(c.Param("command"))
		if err != nil || command.Version() != 7 {
			respond.Error(c, 400, "invalid_request", "invalid reorder command")
			return
		}
	}
	var result *ReorderLevelReceipt
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if err := stockReference(tx, "pharmacy_catalogue_products", p.TenantID, outlet, product); err != nil {
			return err
		}
		q := tx.Where("tenant_id=? AND outlet_id=? AND product_id=?", p.TenantID, outlet, product)
		if receipt {
			q = q.Where("id=?", command)
		} else {
			q = q.Order("version DESC")
		}
		var row reorderLevel
		if err := q.First(&row).Error; err != nil {
			if !receipt && errors.Is(err, gorm.ErrRecordNotFound) {
				return lowStockReadAudit(c, tx, p, "reorder_level", product, "record_read")
			}
			return err
		}
		value := row.receipt()
		result = &value
		return lowStockReadAudit(c, tx, p, "reorder_level", row.ID, "record_read")
	})
	if err != nil {
		lowStockError(c, err)
		return
	}
	if receipt {
		respond.OK(c, result)
	} else {
		respond.OK(c, struct {
			Level *ReorderLevelReceipt `json:"level"`
		}{result})
	}
}

func (h *catalogueHandlers) putReorderLevel(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	product, ok := catalogueID(c)
	if !ok {
		return
	}
	perms, _ := authz.PermissionsFrom(c)
	if !perms.Has(PermStockRead) {
		respond.Error(c, 403, "forbidden", "stock read permission required")
		return
	}
	command, err := uuid.Parse(c.Param("command"))
	if err != nil || command.Version() != 7 {
		respond.Error(c, 400, "invalid_request", "invalid reorder command")
		return
	}
	var request reorderLevelRequest
	if !decodeCatalogue(c, &request) {
		return
	}
	in := reorderLevelInput(request)
	var result reorderLevel
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		var item catalogueProduct
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select(productColumns).Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, product).First(&item).Error; err != nil {
			return err
		}
		err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, command).First(&result).Error
		if err == nil {
			sameMinimum := (result.MinimumUnits == nil && in.MinimumUnits == nil) || (result.MinimumUnits != nil && in.MinimumUnits != nil && *result.MinimumUnits == *in.MinimumUnits)
			if result.ProductID != product || result.ExpectedVersion != *in.ExpectedVersion || result.ProductVersion != *in.ProductVersion || result.ActorSubject != p.Subject || !sameMinimum {
				return errCatalogueVersion
			}
			return lowStockReadAudit(c, tx, p, "reorder_level", command, "command_recovered")
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var version int64
		if err := tx.Model(&reorderLevel{}).Select("COALESCE(MAX(version),0)").Where("tenant_id=? AND outlet_id=? AND product_id=?", p.TenantID, outlet, product).Scan(&version).Error; err != nil {
			return err
		}
		if version != *in.ExpectedVersion || item.Version != *in.ProductVersion || item.Status != "active" {
			return errCatalogueVersion
		}
		result = reorderLevel{ID: command, TenantID: uuid.MustParse(p.TenantID), OutletID: outlet, ProductID: product, MinimumUnits: in.MinimumUnits, ExpectedVersion: version, ProductVersion: item.Version, Version: version + 1, UnitOfIssue: item.UnitOfIssue, ActorSubject: p.Subject}
		return tx.Omit("CreatedAt").Clauses(clause.Returning{}).Create(&result).Error
	})
	if err != nil {
		lowStockError(c, err)
		return
	}
	respond.OK(c, result.receipt())
}

type lowStockProduct struct {
	LowStockProduct `gorm:"embedded"`
	CreatedAt       time.Time `json:"-"`
}

func (p lowStockProduct) PageKey() (time.Time, uuid.UUID) { return p.CreatedAt, p.ID }

func lowStockSource(tx *gorm.DB, tenant string, outlet uuid.UUID, observed time.Time) *gorm.DB {
	return tx.Raw(`WITH available AS MATERIALIZED(
 SELECT COALESCE(jsonb_object_agg(product_id::text,units),'{}'::jsonb) AS by_product
 FROM(SELECT product_id,SUM(on_hand::numeric) AS units
 FROM pharmacy_sellable_product_buckets(?,?,NULL,
 timezone((SELECT timezone FROM pharmacy_outlets WHERE tenant_id=? AND id=?),?::timestamptz)::date)
 GROUP BY product_id)totals)
 SELECT p.id,p.outlet_id,p.created_at,p.sku,p.brand_name,p.unit_of_issue,r.minimum_units,
 COALESCE(((SELECT by_product FROM available)->>p.id::text)::numeric,0)::text AS available_units,
 ? AS observed_at,to_char(timezone(o.timezone,?::timestamptz)::date,'YYYY-MM-DD') AS local_date,o.timezone AS time_zone
 FROM pharmacy_catalogue_products p
 JOIN LATERAL(SELECT minimum_units,unit_of_issue FROM pharmacy_reorder_levels
 WHERE tenant_id=p.tenant_id AND outlet_id=p.outlet_id AND product_id=p.id ORDER BY version DESC LIMIT 1)r ON true
 JOIN pharmacy_outlets o ON o.tenant_id=p.tenant_id AND o.id=p.outlet_id
 WHERE p.tenant_id=? AND p.outlet_id=? AND p.status='active' AND r.minimum_units IS NOT NULL
 AND r.unit_of_issue=p.unit_of_issue AND COALESCE(((SELECT by_product FROM available)->>p.id::text)::numeric,0)<=r.minimum_units`,
		tenant, outlet, tenant, outlet, observed, observed.UTC().Format(time.RFC3339Nano), observed, tenant, outlet)
}

func (h *catalogueHandlers) listLowStock(c *gin.Context, params pagination.Params) ([]lowStockProduct, error) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return nil, nil
	}
	if !reorderReadQuery(c, true) {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	var rows []lowStockProduct
	err := h.transaction(ctx, p, outlet, false, func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL statement_timeout='8s'").Error; err != nil {
			return err
		}
		var observed time.Time
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&observed).Error; err != nil {
			return err
		}
		if err := tenantdb.ApplyKeyset(tx, params).Table("(?) low_stock", lowStockSource(tx, p.TenantID, outlet, observed)).Find(&rows).Error; err != nil {
			return err
		}
		return lowStockReadAudit(c, tx, p, "low_stock", outlet, "list_read")
	})
	if err != nil {
		lowStockError(c, err)
	}
	return rows, nil
}
