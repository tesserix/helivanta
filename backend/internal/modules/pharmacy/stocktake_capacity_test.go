package pharmacy_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

// ADR-0073's latency budgets are measured alone, outside the parallel coverage run.
func TestStocktakeCapacityAt10000Buckets(t *testing.T) {
	if os.Getenv("HELIVANTA_STOCKTAKE_CAPACITY") != "1" {
		t.Skip("run the isolated Stocktake capacity workflow")
	}
	r, db := stocktakeHarness(t)
	product, location, firstBatch := stockFixture(t, r)
	fixtureStart := time.Now()
	for i := range 10000 {
		batch := firstBatch
		if i > 0 {
			batch = uuid.Must(uuid.NewV7()).String()
			response := do(r, "PUT", outletPath("/stock/batches/")+batch, "editor", fmt.Sprintf(`{"product_id":%q,"lot_number":"TEST-CAPACITY-%d","expires_on":"2030-10-31","mrp_minor":12500}`, product, i))
			require.Equal(t, 200, response.Code, "batch %d", i)
		}
		response := do(r, "PUT", outletPath("/stock/movements/")+uuid.Must(uuid.NewV7()).String(), "editor", stockBody(location, batch, "receipt", fmt.Sprintf("TEST-CAPACITY-%d", i), 10))
		require.Equal(t, 200, response.Code, "receipt %d", i)
	}
	t.Logf("created 10000 distinct stocked batches through normal APIs in %s", time.Since(fixtureStart))
	path := outletPath("/stock/stocktakes/") + uuid.Must(uuid.NewV7()).String()
	start := time.Now()
	response := do(r, "PUT", path, "editor", fmt.Sprintf(`{"selection":"all","product_ids":[],"quarantine_location_id":%q,"reason":"TEST capacity count"}`, location))
	startElapsed := time.Since(start)
	t.Logf("10000-bucket start returned HTTP %d in %s", response.Code, startElapsed)
	require.Equal(t, 200, response.Code, response.Body.String())
	var header struct {
		SnapshotRows int `json:"snapshot_rows"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &header))
	require.Equal(t, 10000, header.SnapshotRows)
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.pharmacy_subject','user-editor',true),set_config('app.pharmacy_outlet',?,true),set_config('app.pharmacy_id',?,true)`, pharmaOutlet, pharmaOrganization).Error; err != nil {
			return err
		}
		var audits struct{ Total, Attributed int64 }
		if err := tx.Raw(`SELECT count(*) total,count(*)FILTER(WHERE a.actor_subject='user-editor' AND a.changed_fields='{}'::text[]) attributed
 FROM audit_events a JOIN pharmacy_stocktake_lines l ON l.tenant_id=a.tenant_id AND l.id=a.resource_id
 WHERE l.tenant_id=? AND l.outlet_id=? AND l.stocktake_id=? AND a.resource_type='pharmacy_stocktake_lines' AND a.action='insert'`, testutil.TenantA, pharmaOutlet, strings.TrimPrefix(path, outletPath("/stock/stocktakes/"))).Scan(&audits).Error; err != nil {
			return err
		}
		require.EqualValues(t, 10000, audits.Total)
		require.Equal(t, audits.Total, audits.Attributed, "every line retains its attributable insert evidence")
		return nil
	}))
	t.Logf("10000-bucket start: %s", startElapsed)
	require.Less(t, startElapsed, 5*time.Second, "ADR-0073 start budget")

	type line struct {
		ID        string `json:"id"`
		BookUnits int64  `json:"book_units"`
	}
	var pageDurations []time.Duration
	var all []line
	pageURL := path + "/lines?limit=100"
	seen := make(map[string]bool, 10000)
	for pages := 0; ; pages++ {
		require.Less(t, pages, 101, "pagination must terminate")
		start = time.Now()
		response = do(r, "GET", pageURL, "reader", "")
		pageDurations = append(pageDurations, time.Since(start))
		require.Equal(t, 200, response.Code, response.Body.String())
		var page struct {
			Data []line `json:"data"`
			Page struct {
				NextCursor string `json:"next_cursor"`
				HasMore    bool   `json:"has_more"`
			} `json:"page"`
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &page))
		for _, row := range page.Data {
			require.False(t, seen[row.ID], "snapshot page repeated a bucket")
			seen[row.ID] = true
		}
		all = append(all, page.Data...)
		if !page.Page.HasMore {
			break
		}
		require.NotEmpty(t, page.Page.NextCursor)
		pageURL = path + "/lines?limit=100&cursor=" + url.QueryEscape(page.Page.NextCursor)
	}
	require.Len(t, all, 10000)
	slices.Sort(pageDurations)
	p99 := pageDurations[(len(pageDurations)*99+99)/100-1]
	t.Logf("%d snapshot pages p99=%s max=%s", len(pageDurations), p99, pageDurations[len(pageDurations)-1])
	require.Less(t, p99, 300*time.Millisecond, "ADR-0073 page budget")
	for offset := 0; offset < len(all); offset += 100 {
		counts := make([]map[string]any, 0, 100)
		for i, row := range all[offset : offset+100] {
			require.EqualValues(t, 10, row.BookUnits)
			units := row.BookUnits
			if offset+i < 500 {
				units--
			}
			counts = append(counts, map[string]any{"line_id": row.ID, "counted_units": units})
		}
		body, err := json.Marshal(map[string]any{"expected_version": offset / 100, "counts": counts, "reason": "TEST capacity observations"})
		require.NoError(t, err)
		response = do(r, "PUT", path+"/counts/"+uuid.Must(uuid.NewV7()).String(), "editor", string(body))
		require.Equal(t, 200, response.Code, "count command %d: %s", offset/100, response.Body.String())
	}
	submitStarted := time.Now()
	response = do(r, "PUT", path+"/decisions/"+uuid.Must(uuid.NewV7()).String(), "editor", `{"decision":"submit","expected_version":100,"reason":"TEST capacity submission"}`)
	submitElapsed := time.Since(submitStarted)
	t.Logf("10000-bucket submit returned HTTP %d in %s", response.Code, submitElapsed)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Less(t, submitElapsed, 5*time.Second, "complete snapshot submission must fit the command budget")
	approvalPath := path + "/decisions/" + uuid.Must(uuid.NewV7()).String()
	body := `{"decision":"approve","expected_version":101,"reason":"TEST independent capacity review","extra_units_disposition":"no_extra_units"}`
	beforeCosts := stocktakeFunctionCosts(t, db)
	profileCtx, stopProfile := context.WithCancel(t.Context())
	profileDone := make(chan struct{})
	var activeQueries []string
	go func() {
		defer close(profileDone)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		last := ""
		for {
			select {
			case <-profileCtx.Done():
				return
			case <-ticker.C:
				var rows []struct {
					WaitType  string
					WaitEvent string
					Query     string
				}
				err := db.WithTenant(profileCtx, testutil.TenantA, func(tx *gorm.DB) error {
					return tx.Raw(`SELECT COALESCE(wait_event_type,'') AS wait_type,COALESCE(wait_event,'') AS wait_event,left(query,240) AS query FROM pg_stat_activity WHERE datname=current_database() AND usename=current_user AND pid<>pg_backend_pid() AND state='active'`).Scan(&rows).Error
				})
				if err == nil {
					for _, row := range rows {
						sample := row.WaitType + "/" + row.WaitEvent + " " + row.Query
						if sample != last && len(activeQueries) < 24 {
							activeQueries = append(activeQueries, sample)
							last = sample
						}
					}
				}
			}
		}
	}()
	start = time.Now()
	response = do(r, "PUT", approvalPath, "reviewer", body)
	postElapsed := time.Since(start)
	stopProfile()
	<-profileDone
	t.Logf("500-adjustment approval returned HTTP %d in %s; active statements: %v", response.Code, postElapsed, activeQueries)
	require.Equal(t, 200, response.Code, response.Body.String())
	var receipt struct {
		State           string `json:"state"`
		AdjustmentCount int    `json:"adjustment_count"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &receipt))
	require.Equal(t, "posted", receipt.State)
	require.Equal(t, 500, receipt.AdjustmentCount)
	t.Logf("500-adjustment post on 10000-bucket count: %s", postElapsed)
	replayed := do(r, "PUT", approvalPath, "reviewer", body)
	require.Equal(t, 200, replayed.Code, replayed.Body.String())
	require.JSONEq(t, response.Body.String(), replayed.Body.String())
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.pharmacy_subject','user-reviewer',true),set_config('app.pharmacy_outlet',?,true),set_config('app.pharmacy_id',?,true)`, pharmaOutlet, pharmaOrganization).Error; err != nil {
			return err
		}
		var ledger struct{ Corrections, Units int64 }
		if err := tx.Raw(`SELECT count(*)FILTER(WHERE kind='correction')corrections,COALESCE(sum(quantity_units),0)units FROM pharmacy_stock_movements WHERE tenant_id=? AND outlet_id=?`, testutil.TenantA, pharmaOutlet).Scan(&ledger).Error; err != nil {
			return err
		}
		require.EqualValues(t, 500, ledger.Corrections, "replay must not create additional physical corrections")
		require.EqualValues(t, 99500, ledger.Units, "only the 500 observed shortages reduce the opening 100000 units")
		return nil
	}))
	for name, cost := range stocktakeFunctionCosts(t, db) {
		before := beforeCosts[name]
		if cost.Calls > before.Calls {
			t.Logf("approval SQL function %s calls=%d total_ms=%.2f self_ms=%.2f", name, cost.Calls-before.Calls, cost.TotalMS-before.TotalMS, cost.SelfMS-before.SelfMS)
		}
	}
	require.Less(t, postElapsed, 5*time.Second, "ADR-0073 post budget")
}

type stocktakeFunctionCost struct {
	Function string
	Calls    int64
	TotalMS  float64
	SelfMS   float64
}

func stocktakeFunctionCosts(t *testing.T, db *tenantdb.DB) map[string]stocktakeFunctionCost {
	t.Helper()
	result := map[string]stocktakeFunctionCost{}
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		var costs []stocktakeFunctionCost
		if err := tx.Raw(`SELECT funcname AS function,calls,total_time AS total_ms,self_time AS self_ms FROM pg_stat_user_functions WHERE schemaname=current_schema()`).Scan(&costs).Error; err != nil {
			return err
		}
		for _, cost := range costs {
			result[cost.Function] = cost
		}
		return nil
	}))
	return result
}
