package awsdevdb

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/stretchr/testify/require"
)

func TestSharedTargetRejectsReplacementOrWeakenedControls(t *testing.T) {
	valid := func() rdstypes.DBInstance {
		return rdstypes.DBInstance{DBInstanceIdentifier: aws.String("development-shared-postgres"), DbiResourceId: aws.String(sharedResource), DBInstanceArn: aws.String("arn:aws:rds:" + region + ":" + account + ":db:development-shared-postgres"), DBInstanceStatus: aws.String("available"), Engine: aws.String("postgres"), EngineVersion: aws.String("17.9"), StorageEncrypted: aws.Bool(true), DeletionProtection: aws.Bool(true), Endpoint: &rdstypes.Endpoint{Address: aws.String(sharedHost), Port: aws.Int32(5432)}, DBSubnetGroup: &rdstypes.DBSubnetGroup{VpcId: aws.String(sharedVPC)}, MasterUsername: aws.String("synthetic_admin"), MasterUserSecret: &rdstypes.MasterUserSecret{SecretArn: aws.String("arn:aws:secretsmanager:" + region + ":" + account + ":secret:rds!db-synthetic-ABC123")}}
	}
	require.NoError(t, validateTarget(valid()))
	for _, mutate := range []func(*rdstypes.DBInstance){
		func(d *rdstypes.DBInstance) { d.DbiResourceId = aws.String("replacement") },
		func(d *rdstypes.DBInstance) { d.DBInstanceArn = aws.String("another-account") },
		func(d *rdstypes.DBInstance) { d.PubliclyAccessible = aws.Bool(true) },
		func(d *rdstypes.DBInstance) { d.StorageEncrypted = aws.Bool(false) },
		func(d *rdstypes.DBInstance) { d.DeletionProtection = aws.Bool(false) },
		func(d *rdstypes.DBInstance) { d.Endpoint.Address = aws.String("production.example") },
		func(d *rdstypes.DBInstance) { d.DBSubnetGroup.VpcId = aws.String("wrong-vpc") },
		func(d *rdstypes.DBInstance) { d.MasterUserSecret = nil },
		func(d *rdstypes.DBInstance) { d.EngineVersion = aws.String("16.4") },
	} {
		target := valid()
		mutate(&target)
		require.Error(t, validateTarget(target))
	}
}

func TestInvalidOperatorOptionsStopBeforeCloudAccess(t *testing.T) {
	for _, options := range []Options{
		{Profile: "production", LocalPort: 16444, CAFile: "synthetic"},
		{Profile: "tesserix-development", LocalPort: 80, CAFile: "synthetic"},
		{Profile: "tesserix-development", LocalPort: 1 << 40, CAFile: "synthetic"},
		{Profile: "tesserix-development", LocalPort: 16444, CAFile: "synthetic", Apply: true, ProbeRoles: true},
	} {
		_, err := Run(t.Context(), options)
		require.Error(t, err)
	}
}

func TestSSMConnectionRetainsVerifiedRDSHostnameAndNoPlaintextFallback(t *testing.T) {
	options := Options{Profile: "tesserix-development", LocalPort: 16444, CAFile: "../../../infra/aws/certs/rds-ap-south-1-bundle.pem"}
	cfg, err := connectionConfig(options, "synthetic_admin", "synthetic_private_password")
	require.NoError(t, err)
	require.Equal(t, sharedHost, cfg.Host)
	require.Equal(t, sharedHost, cfg.TLSConfig.ServerName)
	require.False(t, cfg.TLSConfig.InsecureSkipVerify)
	require.Equal(t, uint16(tls.VersionTLS12), cfg.TLSConfig.MinVersion)
	require.NotNil(t, cfg.TLSConfig.RootCAs)
	require.Empty(t, cfg.Fallbacks)
	bad := filepath.Join(t.TempDir(), "synthetic-private-file")
	require.NoError(t, os.WriteFile(bad, []byte("synthetic-invalid-ca"), 0600))
	options.CAFile = bad
	_, err = connectionConfig(options, "synthetic_admin", "synthetic_private_password")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "synthetic")
}

func TestExistingSecretRequiresOwnershipCurrentVersionAndExactAWSAccount(t *testing.T) {
	for _, scenario := range []string{"valid", "unmanaged", "foreign-account", "wrong-host", "old-version"} {
		t.Run(scenario, func(t *testing.T) {
			name := "helivanta/development/outbox"
			secretARN := "arn:aws:secretsmanager:" + region + ":" + account + ":secret:" + name + "-ABC123"
			if scenario == "foreign-account" {
				secretARN = strings.Replace(secretARN, account, "000000000000", 1)
			}
			gets, writes := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				var body any
				switch r.Header.Get("X-Amz-Target") {
				case "secretsmanager.DescribeSecret":
					manager := "helivanta-development-bootstrap"
					if scenario == "unmanaged" {
						manager = "somebody-else"
					}
					body = map[string]any{"ARN": secretARN, "Name": name, "Tags": []map[string]string{{"Key": "Product", "Value": "helivanta"}, {"Key": "Environment", "Value": "development"}, {"Key": "ManagedBy", "Value": manager}}}
				case "secretsmanager.GetSecretValue":
					gets++
					host := sharedHost
					if scenario == "wrong-host" {
						host = "production.example"
					}
					raw, err := json.Marshal(secretDocument{Host: host, Port: 5432, DBName: Database, Username: "helivanta_outbox_dispatcher", Password: strings.Repeat("synthetic", 8)})
					require.NoError(t, err)
					stage := "AWSCURRENT"
					if scenario == "old-version" {
						stage = "AWSPREVIOUS"
					}
					body = map[string]any{"ARN": secretARN, "Name": name, "SecretString": string(raw), "VersionStages": []string{stage}}
				default:
					writes++
					w.WriteHeader(http.StatusForbidden)
					return
				}
				require.NoError(t, json.NewEncoder(w).Encode(body))
			}))
			t.Cleanup(server.Close)
			manager := secretsmanager.NewFromConfig(aws.Config{Region: region, Credentials: credentials.NewStaticCredentialsProvider("synthetic", "synthetic", ""), HTTPClient: server.Client(), RetryMaxAttempts: 1}, func(o *secretsmanager.Options) { o.BaseEndpoint = aws.String(server.URL) })
			password, err := ensureCredential(t.Context(), manager, "outbox", "helivanta_outbox_dispatcher")
			if scenario == "valid" {
				require.NoError(t, err)
				require.NotEmpty(t, password)
			} else {
				require.Error(t, err)
				require.Empty(t, password)
			}
			if scenario == "unmanaged" || scenario == "foreign-account" {
				require.Zero(t, gets)
			}
			require.Zero(t, writes, "an existing credential must never be reset or rotated")
		})
	}
}

func TestCredentialCreationIsScopedAndProviderErrorsStayPrivate(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "created", true: "provider-unavailable"}[fail], func(t *testing.T) {
			writes := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				if r.Header.Get("X-Amz-Target") == "secretsmanager.DescribeSecret" {
					w.WriteHeader(http.StatusBadRequest)
					require.NoError(t, json.NewEncoder(w).Encode(map[string]string{"__type": "ResourceNotFoundException", "Message": "synthetic-absent"}))
					return
				}
				require.Equal(t, "secretsmanager.CreateSecret", r.Header.Get("X-Amz-Target"))
				writes++
				var request struct {
					Name, SecretString string
					Tags               []struct{ Key, Value string }
				}
				require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
				require.Equal(t, "helivanta/development/database-app", request.Name)
				var stored secretDocument
				require.NoError(t, json.Unmarshal([]byte(request.SecretString), &stored))
				require.Equal(t, sharedHost, stored.Host)
				require.Equal(t, Database, stored.DBName)
				require.Equal(t, "hms_app", stored.Username)
				require.Len(t, stored.Password, 43)
				require.Len(t, request.Tags, 3)
				if fail {
					w.WriteHeader(http.StatusForbidden)
					require.NoError(t, json.NewEncoder(w).Encode(map[string]string{"__type": "AccessDeniedException", "Message": "synthetic-private-provider-data"}))
					return
				}
				require.NoError(t, json.NewEncoder(w).Encode(map[string]string{"ARN": "arn:aws:secretsmanager:" + region + ":" + account + ":secret:" + request.Name + "-ABC123", "Name": request.Name}))
			}))
			t.Cleanup(server.Close)
			manager := secretsmanager.NewFromConfig(aws.Config{Region: region, Credentials: credentials.NewStaticCredentialsProvider("synthetic", "synthetic", ""), HTTPClient: server.Client(), RetryMaxAttempts: 1}, func(o *secretsmanager.Options) { o.BaseEndpoint = aws.String(server.URL) })
			password, err := ensureCredential(t.Context(), manager, "database-app", "hms_app")
			if fail {
				require.Error(t, err)
				require.Empty(t, password)
				require.NotContains(t, err.Error(), "provider-data")
			} else {
				require.NoError(t, err)
				require.Len(t, password, 43)
			}
			require.Equal(t, 1, writes)
			missing, readErr := readExistingCredential(t.Context(), manager, "database-app", "hms_app")
			require.Error(t, readErr)
			require.Empty(t, missing)
			require.Equal(t, 1, writes, "a schema credential lookup must never create or rotate a secret")
		})
	}
}
