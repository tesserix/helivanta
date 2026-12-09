package main

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/release"
)

func TestUnapprovedOrAmbiguousReleaseTaskCannotReachCloud(t *testing.T) {
	for _, args := range [][]string{{"--apply"}, {"--initialize", "--apply"}, {"--initialize", "--apply", "--expect-schema", "wrong"}, {"--initialize", "--policy-file", "policy.json"}, {"--manifest-only", "--apply"}, {"--policy-file", "policy.json"}, {"--policy-file", "policy.json", "--command-id", "bad", "--expect-version", "1", "--reason", "reviewed"}, {"--ssm-port", "1"}} {
		_, err := parseOptions(args)
		require.Error(t, err, args)
	}
	plan, err := parseOptions([]string{"--initialize"})
	require.NoError(t, err)
	require.False(t, plan.apply)
	approved, err := parseOptions([]string{"--initialize", "--apply", "--expect-schema", release.DatabaseSchemaSHA256()})
	require.NoError(t, err)
	require.True(t, approved.apply)
	ids, err := baseMigrationIDs()
	require.NoError(t, err)
	require.Len(t, ids, 408)
}
