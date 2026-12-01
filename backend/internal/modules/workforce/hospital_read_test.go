package workforce_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/testutil"
)

// #1938: the details page names its hospital from a bounded read with the list's scoping.
func TestHospitalReadIsOneAccessibleHospitalInTheTenant(t *testing.T) {
	r, _ := newProfileHarness(t)
	id, root := managedHospital(t, r)

	result := testutil.Do(r, "GET", root, "admin", "")
	require.Equal(t, 200, result.Code, result.Body.String())
	var row struct {
		ID                      string `json:"id"`
		Name                    string `json:"name"`
		AccessLevel             string `json:"access_level"`
		BusinessProfileComplete bool   `json:"business_profile_complete"`
	}
	require.NoError(t, json.Unmarshal(result.Body.Bytes(), &row))
	require.Equal(t, id, row.ID)
	require.Equal(t, "TEST Hospital", row.Name)
	require.Equal(t, "manager", row.AccessLevel)
	require.False(t, row.BusinessProfileComplete)

	// The permission without an access grant discloses nothing, as in the list.
	require.Equal(t, 404, testutil.Do(r, "GET", root, "reader", "").Code)
	require.Equal(t, 200, testutil.Do(r, "PUT", root+"/access/user-reader", "admin", `{"level":"reader"}`).Code)
	result = testutil.Do(r, "GET", root, "reader", "")
	require.Equal(t, 200, result.Code, result.Body.String())
	require.NoError(t, json.Unmarshal(result.Body.Bytes(), &row))
	require.Equal(t, "reader", row.AccessLevel)

	require.Equal(t, 404, testutil.Do(r, "GET", root, "foreign", "").Code, "another tenant's hospital is not found")
	require.Equal(t, 403, testutil.Do(r, "GET", root, "denied", "").Code, "a member without the permission is refused")
	require.Equal(t, 404, testutil.Do(r, "GET", "/v1/workforce/hospitals/"+uuid.Must(uuid.NewV7()).String(), "admin", "").Code)
}
