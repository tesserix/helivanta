package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountDatabaseCredentialIsBoundToTheUnprivilegedDevRole(t *testing.T) {
	ca := filepath.Join("..", "..", "..", "infra", "aws", "certs", "rds-ap-south-1-bundle.pem")
	valid := map[string]any{"host": sharedHost, "port": 5432, "dbname": "helivanta_development", "username": "hms_app", "password": strings.Repeat("synthetic", 8)}
	raw, err := json.Marshal(valid)
	require.NoError(t, err)
	config, err := databaseConfig(raw, ca)
	require.NoError(t, err)
	require.Equal(t, "hms_app", config.User)
	require.Equal(t, "helivanta_development", config.Database)
	require.Equal(t, sharedHost, config.Host)
	require.Equal(t, sharedHost, config.TLSConfig.ServerName)
	require.Empty(t, config.Fallbacks)
	require.NotNil(t, config.TLSConfig.RootCAs)
	for _, field := range []string{"host", "dbname", "username"} {
		t.Run(field, func(t *testing.T) {
			changed := map[string]any{}
			for k, v := range valid {
				changed[k] = v
			}
			changed[field] = "foreign-owner"
			body, encodeErr := json.Marshal(changed)
			require.NoError(t, encodeErr)
			_, parseErr := databaseConfig(body, ca)
			require.Error(t, parseErr)
			require.NotContains(t, parseErr.Error(), valid["password"])
		})
	}
	valid["owner_dsn"] = "must-never-be-accepted"
	raw, err = json.Marshal(valid)
	require.NoError(t, err)
	_, err = databaseConfig(raw, ca)
	require.Error(t, err)
}
func TestAccountRuntimeRefusesWrongTargetBeforeCloudAccess(t *testing.T) {
	_, err := configuredHandler(func(string) string { return "" })
	require.Error(t, err)
	values := map[string]string{"AWS_REGION": "ap-south-1", "AWS_LAMBDA_FUNCTION_NAME": "helivanta-development-account-api", "HELIVANTA_AWS_ACCOUNT_ID": "737498657979", "HELIVANTA_ENV": "aws-development-account", "HELIVANTA_GATEWAY_ROLE_ID": "AROA12345678901234567", "HELIVANTA_ACCOUNT_DATABASE_SECRET_ARN": "arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/database-owner-ABC123", "HELIVANTA_ACCOUNT_HANDSHAKE_SECRET_ARN": "arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/account-handshake-ABC123"}
	_, err = configuredHandler(func(k string) string { return values[k] })
	require.Error(t, err)
	require.NotContains(t, err.Error(), "database-owner")
}
