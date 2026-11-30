package workforce_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/workforce" //nolint:depguard // module under test
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
)

// Workforce seals its tenant tables' policies; a new table outside the reviewed
// purpose policies would turn those flows into 503s. #1767 adds columns instead.
func TestBusinessProfilesKeepWorkforceSealsIntact(t *testing.T) {
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{workforce.New()}})
	for _, check := range []string{
		"workforce_assignment_selection_integrity()", "workforce_operating_selection_integrity()",
		"workforce_stocktake_history_integrity()",
		"workforce_assignment_selection_support()", "workforce_operating_selection_support()",
		"workforce_stocktake_history_support()",
	} {
		var ok []bool
		require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
			return tx.Raw("SELECT " + check).Scan(&ok).Error
		}), check)
		require.Equal(t, []bool{true}, ok, check)
	}
}
