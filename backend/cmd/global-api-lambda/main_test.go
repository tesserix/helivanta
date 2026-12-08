package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeployedLambdaRefusesLocalBypassesAndMissingRuntimeIdentity(t *testing.T) {
	values := map[string]string{
		"HELIVANTA_ENV":                  "dev",
		"GLOBAL_API_UPSTREAMS":           `{"platform":"https://owner.example.invalid"}`,
		"GLOBAL_API_TRUSTED_PROXY_CIDRS": "none",
		"HELIVANTA_AWS_ACCOUNT_ID":       "737498657979",
		"AWS_REGION":                     "ap-south-1",
	}
	getenv := func(key string) string { return values[key] }
	_, err := configuredHandler(getenv)
	require.ErrorContains(t, err, "local development bypasses")
	values["HELIVANTA_ENV"] = "aws-development"
	delete(values, "HELIVANTA_AWS_ACCOUNT_ID")
	_, err = configuredHandler(getenv)
	require.ErrorContains(t, err, "invalid runtime configuration")
	values["HELIVANTA_AWS_ACCOUNT_ID"] = "737498657979"
	_, err = configuredHandler(getenv)
	require.NoError(t, err)
}
