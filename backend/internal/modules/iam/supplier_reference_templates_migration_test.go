package iam_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam" //nolint:depguard // Own module migration tested through its public registration.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestSupplierReferenceTemplateMigrationPreservesAuthority(t *testing.T) {
	const id = "0067_iam_supplier_reference_templates"
	for _, scenario := range []struct{ name, tamper string }{
		{"unchanged authority", ""},
		{"changed operating template source", `CREATE OR REPLACE FUNCTION iam_operating_template_permissions(template text,kind text)RETURNS jsonb LANGUAGE sql IMMUTABLE STRICT AS $$SELECT NULL::jsonb$$;`},
		{"changed unrelated proposal guard", `CREATE OR REPLACE FUNCTION iam_assignment_proposal_guard()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RETURN NEW;END$$;`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			module := iam.New(nil)
			_, db, _, ctx := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{iamBeforeMigration{module, id}}})
			read := func(query string, target any, args ...any) {
				t.Helper()
				require.NoError(t, db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error { return tx.Raw(query, args...).Scan(target).Error }))
			}
			definitions := `SELECT pg_get_functiondef('iam_assignment_governance_integrity()'::regprocedure) assignment,pg_get_functiondef('iam_operating_governance_integrity()'::regprocedure) operating,pg_get_functiondef('iam_staff_selection_integrity()'::regprocedure) selection,md5(pg_get_functiondef('iam_operating_template_permissions(text,text)'::regprocedure)) template`
			var before, after struct{ Assignment, Operating, Selection, Template string }
			read(definitions, &before)
			var original struct{ Permissions string }
			read(`SELECT iam_operating_template_permissions('supply.order_acceptor.v1','supplier')::text permissions`, &original)
			var migration tenantdb.Migration
			for _, current := range module.Migrations() {
				if current.ID == id {
					migration = current
				}
			}
			require.NotEmpty(t, migration.SQL)
			if scenario.tamper != "" {
				require.NoError(t, db.Migrate(ctx, []tenantdb.Migration{{ID: "test_reference_prior_tamper", SQL: scenario.tamper}}))
				err := db.Migrate(ctx, []tenantdb.Migration{migration})
				require.ErrorContains(t, err, "require unchanged prior IAM authority")
				read(definitions, &after)
				require.Equal(t, before.Assignment, after.Assignment)
				require.Equal(t, before.Operating, after.Operating)
				require.Equal(t, before.Selection, after.Selection)
				var added struct{ Permissions *string }
				read(`SELECT iam_operating_template_permissions('supply.supplier_reference_sender.v1','supplier')::text permissions`, &added)
				require.Nil(t, added.Permissions, "refusal must not leave new duties")
				return
			}
			require.NoError(t, db.Migrate(ctx, []tenantdb.Migration{migration}))
			read(definitions, &after)
			require.NotEqual(t, before.Template, after.Template)
			require.Equal(t, 1, strings.Count(before.Operating, "'"+before.Template+"'"))
			require.Equal(t, strings.ReplaceAll(before.Operating, "'"+before.Template+"'", "'"+after.Template+"'"), after.Operating, "only the intended template fingerprint may change")
			require.Equal(t, before.Assignment, after.Assignment)
			require.Equal(t, before.Selection, after.Selection)
			var integrity struct{ Assignment, Operating, Selection bool }
			read(`SELECT iam_assignment_governance_integrity() assignment,iam_operating_governance_integrity() operating,iam_staff_selection_integrity() selection`, &integrity)
			require.True(t, integrity.Assignment)
			require.True(t, integrity.Operating)
			require.True(t, integrity.Selection)
			var existing struct{ Permissions string }
			read(`SELECT iam_operating_template_permissions('supply.order_acceptor.v1','supplier')::text permissions`, &existing)
			require.Equal(t, original, existing, "existing acceptors gain no transmission or configuration authority")
			for _, kind := range []struct{ product, employer string }{{"supply", "supplier"}, {"pharmacy", "pharmacy"}} {
				for _, role := range []string{"reader", "sender", "configurator"} {
					var added struct{ Permissions *string }
					read(`SELECT iam_operating_template_permissions(?,?)::text permissions`, &added, kind.product+".supplier_reference_"+role+".v1", kind.employer)
					require.NotNil(t, added.Permissions)
					require.NotContains(t, *added.Permissions, "supply.supplier_order.accept")
				}
			}
		})
	}
}
