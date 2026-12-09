package awsschema

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestManifestIsStableAndWrongApprovalCannotReachSQL(t *testing.T) {
	first, err := Describe()
	require.NoError(t, err)
	second, err := Describe()
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Positive(t, first.Migrations)
	require.Len(t, first.SHA256, 64)
	_, err = ApplyInitial(t.Context(), nil, "incorrect-reviewed-digest")
	require.Error(t, err)
	require.Contains(t, err.Error(), "manifest")
}
