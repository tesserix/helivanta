package release

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogueProposalsRequireProviderApprovalAndSetupWithoutReleasingStock(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		accounts, setup, proposals, want bool
	}{
		{name: "enabled", accounts: true, setup: true, proposals: true, want: true},
		{name: "provider off", accounts: true, setup: true},
		{name: "setup off", accounts: true, proposals: true},
		{name: "accounts off", setup: true, proposals: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
			payload := fmt.Sprintf(`{"features":{
			 "helivanta.release.team_accounts":{"defaultValue":%t},
			 "helivanta.release.pharmacy_setup":{"defaultValue":%t},
			 "helivanta.release.pharmacy_catalogue_proposals":{"defaultValue":%t},
			 "helivanta.release.pharmacy_catalogue":{"defaultValue":true},
			 "helivanta.release.pharmacy_stock":{"defaultValue":true}
			}}`, tc.accounts, tc.setup, tc.proposals)
			service := testService(t, &payload, &now)
			require.NoError(t, service.Refresh(t.Context()))
			snapshot, err := service.Snapshot(t.Context(), uuid.MustParse("018f8f5b-1111-7111-8111-111111111111"), "TEST-owner")
			require.NoError(t, err)
			require.Equal(t, tc.want, available(t, snapshot, "pharmacy_catalogue_proposals"))
			require.False(t, available(t, snapshot, "pharmacy_catalogue"))
			require.False(t, available(t, snapshot, "pharmacy_stock"))
		})
	}
}

func TestCatalogueProposalOriginalReadsStayBaselineAndNewWorkIsSeparatelyGated(t *testing.T) {
	root := "/v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/rows/:row"
	for _, suffix := range []string{"/selections/latest", "/selections/:command", "/selections"} {
		key, ok := RouteCapability("GET", root+suffix)
		require.True(t, ok)
		require.Equal(t, "baseline", key)
	}
	for _, tc := range []struct{ method, path string }{{"GET", root + "/candidates"}, {"PUT", root + "/selections/:command"}} {
		key, ok := RouteCapability(tc.method, tc.path)
		require.True(t, ok)
		require.Equal(t, "pharmacy_catalogue_proposals", key)
	}
	key, ok := RouteCapability("PUT", "/v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/products/:id/from-drugmaster")
	require.True(t, ok)
	require.Equal(t, "pharmacy_catalogue", key)
}
