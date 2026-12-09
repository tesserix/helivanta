package main

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
)

func TestAuthorizationTaskRequiresTheExactNamedSchemaApproval(t *testing.T) {
	for _, args := range [][]string{
		{"--apply"}, {"--apply", "--expect-schema=wrong"},
		{"--manifest-only", "--apply"}, {"--manifest-only", "--expect-schema=wrong"},
		{"--ssm-port=22"}, {"--unknown"}, {"unexpected"},
	} {
		_, err := parseOptions(args)
		require.Error(t, err, "%v", args)
	}
	for _, args := range [][]string{nil, {"--manifest-only"}, {"--apply", "--expect-schema=" + iam.DatabaseAuthorizationSchemaSHA256()}} {
		_, err := parseOptions(args)
		require.NoError(t, err, "%v", args)
	}
}
