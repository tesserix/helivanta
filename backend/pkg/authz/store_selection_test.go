package authz

import (
	"testing"

	openfga "github.com/openfga/go-sdk"
	"github.com/stretchr/testify/require"
)

// TestSmallestStoreID is the discriminating test for the split-brain
// fix: it exercises the selection rule as a pure function against
// hand-built, deliberately-ordered input, independent of any OpenFGA
// container or ListStores ordering. In particular the first case lists
// the smallest-ID store LAST, so a "first name match wins" (list-order)
// implementation — the pre-fix behavior — would return the wrong ID
// here, while the correct min-ID implementation returns the right one
// regardless of input order.
func TestSmallestStoreID(t *testing.T) {
	t.Run("min ID appears last in list order", func(t *testing.T) {
		stores := []openfga.Store{
			{Id: "01HZZZZZZZZZZZZZZZZZZZZZZZ", Name: "hms-test"},
			{Id: "01HMMMMMMMMMMMMMMMMMMMMMMM", Name: "hms-test"},
			{Id: "01HAAAAAAAAAAAAAAAAAAAAAAA", Name: "hms-test"}, // smallest, listed last
		}
		id, ok := smallestStoreID(stores, "hms-test")
		require.True(t, ok)
		require.Equal(t, "01HAAAAAAAAAAAAAAAAAAAAAAA", id)
	})

	t.Run("single match", func(t *testing.T) {
		stores := []openfga.Store{
			{Id: "01HSINGLE00000000000000000", Name: "hms-test"},
		}
		id, ok := smallestStoreID(stores, "hms-test")
		require.True(t, ok)
		require.Equal(t, "01HSINGLE00000000000000000", id)
	})

	t.Run("no match", func(t *testing.T) {
		stores := []openfga.Store{
			{Id: "01HOTHER0000000000000000000", Name: "some-other-store"},
		}
		_, ok := smallestStoreID(stores, "hms-test")
		require.False(t, ok)
	})

	t.Run("other names interleaved must be ignored", func(t *testing.T) {
		stores := []openfga.Store{
			{Id: "01HAAAAAAAAAAAAAAAAAAAAAAA", Name: "unrelated-store"}, // smaller ID, wrong name
			{Id: "01HZZZZZZZZZZZZZZZZZZZZZZZ", Name: "hms-test"},
			{Id: "01HBBBBBBBBBBBBBBBBBBBBBBB", Name: "another-unrelated-store"},
			{Id: "01HMMMMMMMMMMMMMMMMMMMMMMM", Name: "hms-test"}, // smallest among hms-test matches
		}
		id, ok := smallestStoreID(stores, "hms-test")
		require.True(t, ok)
		require.Equal(t, "01HMMMMMMMMMMMMMMMMMMMMMMM", id)
	})
}

// TestAllStoresReadsEveryPage: ListStores returns one page at a time. A
// store past the first page must still be found, or ensureStore reports
// "not found immediately after create" once more than one page of stores
// exists (seen in CI with one store per integration test).
func TestAllStoresReadsEveryPage(t *testing.T) {
	pages := map[string]struct {
		stores []openfga.Store
		next   string
	}{
		"":   {[]openfga.Store{{Id: "01A", Name: "other"}}, "p2"},
		"p2": {[]openfga.Store{{Id: "01B", Name: "other"}}, "p3"},
		"p3": {[]openfga.Store{{Id: "01C", Name: "hms-test"}}, ""},
	}
	var asked []string
	stores, err := allStores(func(token string) ([]openfga.Store, string, error) {
		asked = append(asked, token)
		p := pages[token]
		return p.stores, p.next, nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"", "p2", "p3"}, asked)
	id, ok := smallestStoreID(stores, "hms-test")
	require.True(t, ok)
	require.Equal(t, "01C", id)
}

// A continuation token that repeats would loop forever; it fails instead.
func TestAllStoresRefusesARepeatedToken(t *testing.T) {
	_, err := allStores(func(string) ([]openfga.Store, string, error) {
		return nil, "same", nil
	})
	require.ErrorContains(t, err, "repeated")
}
