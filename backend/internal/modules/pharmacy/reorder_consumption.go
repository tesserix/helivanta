package pharmacy

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tesserix/helivanta/internal/platform/respond"
)

const consumptionTotalsSQL = `SELECT
 COALESCE(-SUM(m.quantity_units::numeric) FILTER(WHERE m.kind='sale'),0)::text AS sale_units,
 COALESCE(SUM(m.quantity_units::numeric) FILTER(WHERE m.kind='return'),0)::text AS customer_return_units,
 COALESCE(-SUM(m.quantity_units::numeric) FILTER(WHERE m.kind='supplier_dispatch'),0)::text AS supplier_dispatch_units,
 COUNT(*) AS movement_count
 FROM pharmacy_stock_batches b JOIN pharmacy_stock_movements m
 ON m.tenant_id=b.tenant_id AND m.outlet_id=b.outlet_id AND m.batch_id=b.id
 WHERE b.tenant_id=@tenant AND b.outlet_id=@outlet AND b.product_id=@product
 AND m.created_at>=@start AND m.created_at<@end AND m.kind IN('sale','return','supplier_dispatch')`

var errConsumptionWindow = errors.New("invalid consumption window")

func consumptionWindow(c *gin.Context) (time.Time, time.Time, bool) {
	query, queryErr := url.ParseQuery(c.Request.URL.RawQuery)
	valid := queryErr == nil && len(query) == 2
	for _, key := range []string{"from", "through"} {
		valid = valid && len(query[key]) == 1 && query.Get(key) != ""
	}
	from, fromErr := time.Parse(time.DateOnly, query.Get("from"))
	through, throughErr := time.Parse(time.DateOnly, query.Get("through"))
	if !valid || fromErr != nil || throughErr != nil || from.Year() < 1970 || through.Before(from) || through.Sub(from) > 89*24*time.Hour {
		respond.Error(c, 400, "invalid_request", "Choose from and through dates (YYYY-MM-DD) covering 1 to 90 outlet calendar days.")
		return from, through, false
	}
	return from, through, true
}

func (h *catalogueHandlers) getConsumptionEvidence(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	product, ok := catalogueID(c)
	if !ok {
		return
	}
	from, through, ok := consumptionWindow(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	result := ConsumptionEvidence{FromDate: from.Format(time.DateOnly), ThroughDate: through.Format(time.DateOnly)}
	err := h.transaction(ctx, p, outlet, false, func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL statement_timeout='8s'").Error; err != nil {
			return err
		}
		if err := tx.Table("pharmacy_catalogue_products").Clauses(clause.Locking{Strength: "SHARE"}).Select(reorderProductColumns).
			Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, product).Take(&result.Product).Error; err != nil {
			return err
		}
		var snapshot struct {
			ObservedAt time.Time
			Timezone   string
		}
		if err := tx.Raw(`SELECT clock_timestamp() AS observed_at,timezone FROM pharmacy_outlets WHERE tenant_id=? AND id=?`, p.TenantID, outlet).Take(&snapshot).Error; err != nil {
			return err
		}
		zone, err := time.LoadLocation(snapshot.Timezone)
		if err != nil {
			return err
		}
		result.TimeZone = snapshot.Timezone
		result.LocalDate = snapshot.ObservedAt.In(zone).Format(time.DateOnly)
		if result.ThroughDate > result.LocalDate {
			return errConsumptionWindow
		}
		start, end := consumptionBounds(from, through, snapshot.ObservedAt, zone)
		result.ObservedAt = snapshot.ObservedAt.UTC().Format(time.RFC3339Nano)
		result.WindowStartAt = start.UTC().Format(time.RFC3339Nano)
		result.WindowEndAt = end.UTC().Format(time.RFC3339Nano)
		var totals struct {
			SaleUnits, CustomerReturnUnits, SupplierDispatchUnits string
			MovementCount                                         int64
		}
		if err := tx.Raw(consumptionTotalsSQL,
			sql.Named("tenant", p.TenantID), sql.Named("outlet", outlet), sql.Named("product", product), sql.Named("start", start), sql.Named("end", end)).Scan(&totals).Error; err != nil {
			return err
		}
		result.SaleUnits, result.CustomerReturnUnits, result.SupplierDispatchUnits = totals.SaleUnits, totals.CustomerReturnUnits, totals.SupplierDispatchUnits
		result.MovementCount = totals.MovementCount
		return auditRegisterRead(c, tx, "consumption_evidence", p.TenantID, p.Subject, outlet, "record_read", "product_id", product.String(), "from", result.FromDate, "through", result.ThroughDate)
	})
	if errors.Is(err, errConsumptionWindow) {
		respond.Error(c, 400, "invalid_request", "The consumption window cannot end after the outlet's current date.")
		return
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, errPharmacyAccessUnavailable) {
			catalogueError(c, err)
		} else {
			// Failed source or audit reads disclose no partial totals.
			respond.Error(c, 503, "consumption_evidence_unavailable", "Recorded sales and return evidence could not be verified. Refresh before using this view.")
		}
		return
	}
	respond.OK(c, result)
}

func consumptionBounds(from, through, observed time.Time, zone *time.Location) (time.Time, time.Time) {
	start := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, zone)
	end := time.Date(through.Year(), through.Month(), through.Day(), 0, 0, 0, 0, zone).AddDate(0, 0, 1)
	if observed.Before(end) {
		end = observed
	}
	return start, end
}
