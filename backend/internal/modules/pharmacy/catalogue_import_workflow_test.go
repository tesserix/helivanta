package pharmacy_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"

	"github.com/tesserix/helivanta/internal/modules/pharmacy"                           //nolint:depguard // external test importing its own owner
	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract" //nolint:depguard // own data-only contract
)

func TestCatalogueImportWorkflowBoundsRetriesAndKeepsPrivateFailuresOutOfHistory(t *testing.T) {
	for _, tt := range []struct {
		name, reply string
		attempts    int
		failed      bool
	}{{"clean", "stream: OK\x00", 1, false}, {"scanner offline", "stream: PRIVATE-scanner ERROR\x00", 5, true}} {
		t.Run(tt.name, func(t *testing.T) {
			s := newCatalogueSourceScenario(t)
			processor := s.processor(t, tt.reply)
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestWorkflowEnvironment()
			calls := 0
			env.RegisterActivityWithOptions(func(ctx context.Context, in pharmacycontract.CatalogueSourceScanInput) (string, error) {
				calls++
				return processor.ProcessActivity(ctx, in)
			}, activity.RegisterOptions{Name: pharmacy.CatalogueSourceActivityName})
			env.ExecuteWorkflow(pharmacy.CatalogueSourceWorkflow, s.input)
			require.True(t, env.IsWorkflowCompleted())
			require.Equal(t, tt.attempts, calls)
			if tt.failed {
				err := env.GetWorkflowError()
				require.Error(t, err)
				require.False(t, strings.Contains(err.Error(), "PRIVATE"))
				require.Equal(t, "scan_error", s.progress(t)["source_status"])
			} else {
				require.NoError(t, env.GetWorkflowError())
				var status string
				require.NoError(t, env.GetWorkflowResult(&status))
				require.Equal(t, "available", status)
			}
		})
	}
}

func TestCatalogueImportWorkflowRejectsUnscopedInputBeforeAnyActivity(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.ExecuteWorkflow(pharmacy.CatalogueSourceWorkflow, pharmacycontract.CatalogueSourceScanInput{TenantID: "PRIVATE", ScanAttempt: 1})
	require.Error(t, env.GetWorkflowError())
	require.NotContains(t, env.GetWorkflowError().Error(), "PRIVATE")
	_, err := pharmacy.CatalogueSourceWorkflowID(pharmacycontract.CatalogueSourceScanInput{TenantID: "PRIVATE", ScanAttempt: 1})
	require.Error(t, err)
}
