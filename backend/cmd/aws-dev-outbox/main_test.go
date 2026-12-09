package main

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/awsschema"
)

func TestOutboxTaskRequiresTheExactNamedGrantApproval(t *testing.T) {
	plan, err := awsschema.DescribeOutboxPublication()
	require.NoError(t, err)
	for _, args := range [][]string{
		{"--apply"}, {"--apply", "--expect-schema=wrong"},
		{"--manifest-only", "--apply"}, {"--manifest-only", "--expect-schema=wrong"},
		{"--ssm-port=22"}, {"--unknown"}, {"unexpected"},
	} {
		_, err := parseOptions(args)
		require.Error(t, err, "%v", args)
	}
	for _, args := range [][]string{nil, {"--manifest-only"}, {"--apply", "--expect-schema=" + plan.SchemaSHA256}} {
		_, err := parseOptions(args)
		require.NoError(t, err, "%v", args)
	}
}
