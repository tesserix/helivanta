package drugmaster_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/drugmaster" //nolint:depguard // own module under test
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"gorm.io/gorm"
)

func TestOutletCatalogueQueriesUseBoundedIndexedCandidates(t *testing.T) {
	s := newStack(t)
	file := largeSyntheticCatalogue("outlet-plan-fixture", 100000)
	barcode := "8901234567890"
	file.Products[123].GTIN = &barcode
	s.publish(t, file)
	var database string
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT current_database()`).Scan(&database).Error
	}))
	testinfra.AnalyzeDrugCatalogue(t, database)
	var leakproof, rls, forced bool
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT p.proleakproof,c.relrowsecurity,c.relforcerowsecurity FROM pg_operator o JOIN pg_proc p ON p.oid=o.oprcode JOIN pg_class c ON c.oid='public.drugmaster_product_versions'::regclass WHERE o.oprnamespace='public'::regnamespace AND o.oprname='%' AND o.oprleft='text'::regtype AND o.oprright='text'::regtype`).Row().Scan(&leakproof, &rls, &forced)
	}))
	require.True(t, rls)
	require.True(t, forced)
	t.Logf("actual index/operator metadata: public.%% leakproof=%t product_versions_rls=%t forced=%t", leakproof, rls, forced)
	const callback = "test:outlet-catalogue-plan"
	var hooks *gorm.DB
	var mu sync.Mutex
	var query string
	var args []any
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		hooks = tx
		return tx.Callback().Row().Before("gorm:row").Register(callback, func(tx *gorm.DB) {
			if tx.DryRun || !strings.HasPrefix(tx.Statement.SQL.String(), "SELECT p.product_id,p.version_id,p.formulation_id,") {
				return
			}
			mu.Lock()
			query, args = tx.Statement.SQL.String(), append([]any(nil), tx.Statement.Vars...)
			mu.Unlock()
		})
	}))
	t.Cleanup(func() { require.NoError(t, hooks.Callback().Row().Remove(callback)) })
	source := drugmaster.New().StockProducts(s.db).(stockproduct.CatalogueSource)
	value := func(s string) *string { return &s }
	brand := file.Products[123].BrandName
	molecule := file.Molecules[123].INNName
	for _, tc := range []struct {
		name string
		in   stockproduct.CatalogueSearch
	}{
		{"brand prefix", stockproduct.CatalogueSearch{Q: brand[:6]}},
		{"similar brand with exact strength", stockproduct.CatalogueSearch{Q: brand[:10] + "z" + brand[11:], Matching: value("similar"), Form: value("tablet"), StrengthValue: value("500"), StrengthUnit: value("mg")}},
		{"similar ingredient", stockproduct.CatalogueSearch{Q: "Moleculx" + molecule[8:], Matching: value("similar")}},
		{"exact GTIN", stockproduct.CatalogueSearch{Q: barcode, Matching: value("similar")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, err := source.SearchCatalogue(t.Context(), tc.in)
			require.NoError(t, err)
			require.NotEmpty(t, page.Data)
			mu.Lock()
			statement, parameters := query, append([]any(nil), args...)
			mu.Unlock()
			require.NotEmpty(t, statement, "inspect the actual owner query rather than a separately copied SQL statement")
			var raw []byte
			var role string
			var superuser, bypass bool
			require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
				if err := tx.Raw(`SELECT current_user,rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user`).Row().Scan(&role, &superuser, &bypass); err != nil {
					return err
				}
				if tc.in.Matching != nil && page.Matching == "similar" {
					if err := tx.Exec(`SELECT set_config('pg_trgm.similarity_threshold','0.4',true)`).Error; err != nil {
						return err
					}
				}
				return tx.Statement.ConnPool.QueryRowContext(tx.Statement.Context, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+statement, parameters...).Scan(&raw)
			}))
			require.False(t, superuser)
			require.False(t, bypass, "explain must run with the real reader's publication policies")
			var plans []catalogueQueryPlan
			require.NoError(t, json.Unmarshal(raw, &plans))
			require.Len(t, plans, 1)
			require.LessOrEqual(t, plans[0].Plan.Rows, float64(21))
			t.Logf("100,000 published packs: mode=%s returned=%d truncated=%t execution_ms=%g plan=%s", page.Matching, len(page.Data), page.Truncated, plans[0].ExecutionMS, raw)
			if page.Matching == "similar" {
				var comparison []byte
				var steward string
				require.NoError(t, s.approver.WithSystem(t.Context(), func(tx *gorm.DB) error {
					if err := tx.Raw(`SELECT current_user`).Scan(&steward).Error; err != nil {
						return err
					}
					if err := tx.Exec(`SELECT set_config('pg_trgm.similarity_threshold','0.4',true)`).Error; err != nil {
						return err
					}
					return tx.Statement.ConnPool.QueryRowContext(tx.Statement.Context, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+statement, parameters...).Scan(&comparison)
				}))
				var stewardPlans []catalogueQueryPlan
				require.NoError(t, json.Unmarshal(comparison, &stewardPlans))
				require.Len(t, stewardPlans, 1)
				var indexes []string
				var names func(cataloguePlanNode)
				names = func(n cataloguePlanNode) {
					if n.Index != "" {
						indexes = append(indexes, n.Index)
					}
					for _, child := range n.Plans {
						names(child)
					}
				}
				names(stewardPlans[0].Plan)
				t.Logf("diagnostic comparison only: steward=%s execution_ms=%g indexes=%v; runtime-reader plan alone determines acceptance", steward, stewardPlans[0].ExecutionMS, indexes)
			}
			seenLargeOwner, seenTrigram := false, false
			var inspect func(cataloguePlanNode)
			inspect = func(n cataloguePlanNode) {
				if n.Index == "drugmaster_published_product_trigram" || n.Index == "drugmaster_published_molecule_trigram" {
					seenTrigram = true
				}
				if n.Relation == "drugmaster_products" || n.Relation == "drugmaster_product_versions" {
					seenLargeOwner = true
				}
				if n.Relation == "drugmaster_products" || n.Relation == "drugmaster_product_versions" || n.Relation == "drugmaster_published_product_search" {
					work := (n.Rows + n.Filtered + n.Rechecked) * n.Loops
					t.Logf("reader=%s node=%s relation=%s index=%s rows=%g loops=%g filtered=%g hits=%g", role, n.Kind, n.Relation, n.Index, n.Rows, n.Loops, n.Filtered, n.Hits)
					require.LessOrEqual(t, work, float64(1000), "a selective pick must not visit the entire 100,000-pack owner or candidate table")
				}
				for _, child := range n.Plans {
					inspect(child)
				}
			}
			inspect(plans[0].Plan)
			require.True(t, seenLargeOwner)
			if page.Matching == "similar" {
				require.True(t, seenTrigram, "the actual spelling candidate query should use the installed trigram indexes")
			}
		})
	}
	t.Run("100 exact template anchors", func(t *testing.T) {
		batch, ok := source.(stockproduct.CatalogueBatchSource)
		require.True(t, ok)
		codes := make([]string, 100)
		for i := range codes {
			codes[i] = file.Products[i*len(file.Products)/len(codes)].Code
		}
		var versions []struct{ ID uuid.UUID }
		require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
			return tx.Raw(`SELECT v.id FROM drugmaster_product_versions v JOIN drugmaster_products p ON p.id=v.product_id WHERE p.code IN ? ORDER BY p.code`, codes).Scan(&versions).Error
		}))
		require.Len(t, versions, 100)
		ids := make([]uuid.UUID, len(versions))
		for i, version := range versions {
			ids[i] = version.ID
		}
		mu.Lock()
		query, args = "", nil
		mu.Unlock()
		require.NoError(t, batch.WithCatalogueProducts(t.Context(), ids, func(_ context.Context, rows []stockproduct.CatalogueProduct) error {
			require.Len(t, rows, 100)
			return nil
		}))
		mu.Lock()
		statement, parameters := query, append([]any(nil), args...)
		mu.Unlock()
		require.NotEmpty(t, statement, "inspect the actual batch owner query")
		var raw []byte
		var role string
		var superuser, bypass bool
		require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
			if err := tx.Raw(`SELECT current_user,rolsuper,rolbypassrls FROM pg_roles WHERE rolname=current_user`).Row().Scan(&role, &superuser, &bypass); err != nil {
				return err
			}
			return tx.Statement.ConnPool.QueryRowContext(tx.Statement.Context, "EXPLAIN (ANALYZE,BUFFERS,FORMAT JSON) "+statement, parameters...).Scan(&raw)
		}))
		require.Equal(t, "hms_app", role)
		require.False(t, superuser)
		require.False(t, bypass)
		var plans []catalogueQueryPlan
		require.NoError(t, json.Unmarshal(raw, &plans))
		require.Len(t, plans, 1)
		require.Equal(t, float64(100), plans[0].Plan.Rows)
		t.Logf("100 exact anchors among 100,000 published packs: execution_ms=%g plan=%s", plans[0].ExecutionMS, raw)
		seenOwner := false
		var inspect func(cataloguePlanNode)
		inspect = func(n cataloguePlanNode) {
			if n.Relation == "drugmaster_products" || n.Relation == "drugmaster_product_versions" || n.Relation == "drugmaster_published_product_search" {
				seenOwner = true
				work := (n.Rows + n.Filtered + n.Rechecked) * n.Loops
				require.LessOrEqual(t, work, float64(1000), "a bounded template batch must not scan the 100,000-pack catalogue")
			}
			for _, child := range n.Plans {
				inspect(child)
			}
		}
		inspect(plans[0].Plan)
		require.True(t, seenOwner)
	})
}

type catalogueQueryPlan struct {
	Plan        cataloguePlanNode `json:"Plan"`
	ExecutionMS float64           `json:"Execution Time"`
}

type cataloguePlanNode struct {
	Kind      string              `json:"Node Type"`
	Relation  string              `json:"Relation Name"`
	Index     string              `json:"Index Name"`
	Rows      float64             `json:"Actual Rows"`
	Loops     float64             `json:"Actual Loops"`
	Rechecked float64             `json:"Rows Removed by Index Recheck"`
	Filtered  float64             `json:"Rows Removed by Filter"`
	Hits      float64             `json:"Shared Hit Blocks"`
	Plans     []cataloguePlanNode `json:"Plans"`
}
