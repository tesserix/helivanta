package awsdevdb

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	rdstypes "github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	secrettypes "github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/jackc/pgx/v5"
)

const (
	account        = "737498657979"
	region         = "ap-south-1"
	sharedHost     = "development-shared-postgres.cjyq4ycy6k97.ap-south-1.rds.amazonaws.com"
	sharedResource = "db-3JVMXNZ43HN2PRVLUOVJWQSAQU"
	sharedVPC      = "vpc-0bdd0f13b1cb22fdd"
	caSHA256       = "ca4a9dc14e06c3f84274eff3ffed0e5d4d3463141593e1159eb4a0904df6cd74"
)

type Options struct {
	Apply      bool
	ProbeRoles bool
	Profile    string
	LocalPort  uint64
	CAFile     string
}

type Report struct {
	Account              string `json:"account"`
	Resource             string `json:"resource"`
	Database             string `json:"database"`
	Plan                 Plan   `json:"plan"`
	Applied              bool   `json:"applied"`
	RoleCount            int    `json:"proposed_role_count"`
	LoginConnectionLimit int    `json:"proposed_login_connection_limit"`
	RoleProbePassed      bool   `json:"role_probe_passed,omitempty"`
}

// Run defaults to catalog-only discovery; Apply is a separately approved first-time initialization.
func Run(ctx context.Context, options Options) (report Report, err error) {
	if options.Profile != "tesserix-development" || options.LocalPort < 1024 || options.LocalPort > 65535 || options.CAFile == "" || options.Apply && options.ProbeRoles {
		return report, errors.New("awsdevdb: invalid development options")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithSharedConfigProfile(options.Profile), awsconfig.WithRegion(region))
	if err != nil {
		return report, errors.New("awsdevdb: development AWS identity unavailable")
	}
	identity, err := sts.NewFromConfig(cfg, func(o *sts.Options) { o.BaseEndpoint = aws.String("https://sts.ap-south-1.amazonaws.com") }).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil || identity == nil || aws.ToString(identity.Account) != account || !strings.HasPrefix(aws.ToString(identity.Arn), "arn:aws:sts::"+account+":assumed-role/AWSReservedSSO_Admin_56a02e9015b54225/") {
		return report, errors.New("awsdevdb: wrong development AWS identity")
	}
	instances, err := rds.NewFromConfig(cfg, func(o *rds.Options) { o.BaseEndpoint = aws.String("https://rds.ap-south-1.amazonaws.com") }).DescribeDBInstances(ctx, &rds.DescribeDBInstancesInput{DBInstanceIdentifier: aws.String("development-shared-postgres")})
	if err != nil || instances == nil || len(instances.DBInstances) != 1 {
		return report, errors.New("awsdevdb: shared database metadata unavailable")
	}
	target := instances.DBInstances[0]
	if err := validateTarget(target); err != nil {
		return report, err
	}
	manager := secretsmanager.NewFromConfig(cfg, func(o *secretsmanager.Options) {
		o.BaseEndpoint = aws.String("https://secretsmanager.ap-south-1.amazonaws.com")
	})
	masterARN := aws.ToString(target.MasterUserSecret.SecretArn)
	master, err := manager.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(masterARN), VersionStage: aws.String("AWSCURRENT")})
	if err != nil || master == nil || aws.ToString(master.ARN) != masterARN || master.SecretString == nil || len(*master.SecretString) > 65536 {
		return report, errors.New("awsdevdb: shared bootstrap credential unavailable")
	}
	var credential struct{ Username, Password string }
	if json.Unmarshal([]byte(*master.SecretString), &credential) != nil || credential.Username != aws.ToString(target.MasterUsername) || credential.Password == "" {
		return report, errors.New("awsdevdb: shared bootstrap credential invalid")
	}
	connection, err := connectionConfig(options, credential.Username, credential.Password)
	if err != nil {
		return report, err
	}
	if !options.Apply && !options.ProbeRoles {
		connection.RuntimeParams["default_transaction_read_only"] = "on"
	}
	admin, err := pgx.ConnectConfig(ctx, connection)
	if err != nil {
		return report, errors.New("awsdevdb: verified shared database connection unavailable")
	}
	defer func() {
		if closeConnection(ctx, admin) != nil {
			err = errors.New("awsdevdb: bootstrap connection cleanup unavailable")
		}
	}()
	plan, err := Inspect(ctx, admin)
	if err != nil {
		return report, err
	}
	report = Report{Account: account, Resource: sharedResource, Database: Database, Plan: plan, RoleCount: len(roles), LoginConnectionLimit: 5}
	if options.ProbeRoles {
		if err := ProbeRoles(ctx, admin); err != nil {
			return report, err
		}
		report.RoleProbePassed = true
		return report, nil
	}
	if !options.Apply {
		return report, nil
	}
	if !plan.Fresh {
		return report, errNotFresh
	}
	if plan.ForeignPublicConnect != 0 {
		return report, errors.New("awsdevdb: foreign product PUBLIC CONNECT must be resolved by its owner before creating new logins")
	}
	if err := ProbeRoles(ctx, admin); err != nil {
		return report, err
	}
	report.RoleProbePassed = true
	owner, err := ensureCredential(ctx, manager, "database-owner", "helivanta")
	if err != nil {
		return report, err
	}
	app, err := ensureCredential(ctx, manager, "database-app", "hms_app")
	if err != nil {
		return report, err
	}
	outbox, err := ensureCredential(ctx, manager, "outbox", "helivanta_outbox_dispatcher")
	if err != nil {
		return report, err
	}
	passwords, err := NewPasswords(owner, app, outbox)
	if err != nil {
		return report, err
	}
	if err := Initialize(ctx, admin, passwords); err != nil {
		return report, err
	}
	report.Applied = true
	return report, nil
}

func validateTarget(target rdstypes.DBInstance) error {
	if aws.ToString(target.DBInstanceIdentifier) != "development-shared-postgres" || aws.ToString(target.DbiResourceId) != sharedResource ||
		aws.ToString(target.DBInstanceArn) != "arn:aws:rds:"+region+":"+account+":db:development-shared-postgres" ||
		aws.ToString(target.DBInstanceStatus) != "available" || aws.ToString(target.Engine) != "postgres" || aws.ToString(target.EngineVersion) != "17.9" ||
		aws.ToBool(target.PubliclyAccessible) || !aws.ToBool(target.StorageEncrypted) || !aws.ToBool(target.DeletionProtection) ||
		target.Endpoint == nil || aws.ToString(target.Endpoint.Address) != sharedHost || aws.ToInt32(target.Endpoint.Port) != 5432 ||
		target.DBSubnetGroup == nil || aws.ToString(target.DBSubnetGroup.VpcId) != sharedVPC || target.MasterUserSecret == nil ||
		!strings.HasPrefix(aws.ToString(target.MasterUserSecret.SecretArn), "arn:aws:secretsmanager:"+region+":"+account+":secret:rds!db-") || aws.ToString(target.MasterUsername) == "" {
		return errors.New("awsdevdb: unexpected shared database target")
	}
	return nil
}

func connectionConfig(options Options, username, password string) (*pgx.ConnConfig, error) {
	ca, err := os.ReadFile(options.CAFile)
	if err != nil {
		return nil, errors.New("awsdevdb: RDS certificate bundle unavailable")
	}
	digest := sha256.Sum256(ca)
	if hex.EncodeToString(digest[:]) != caSHA256 {
		return nil, errors.New("awsdevdb: unrecognized RDS certificate bundle")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("awsdevdb: invalid RDS certificate bundle")
	}
	cfg, err := pgx.ParseConfig("host=localhost port=5432 dbname=postgres user=placeholder password=placeholder sslmode=disable connect_timeout=5")
	if err != nil {
		return nil, errors.New("awsdevdb: connection configuration unavailable")
	}
	cfg.Host, cfg.Port, cfg.User, cfg.Password = sharedHost, 5432, username, password
	cfg.Fallbacks = nil
	cfg.TLSConfig = &tls.Config{RootCAs: roots, ServerName: sharedHost, MinVersion: tls.VersionTLS12}
	cfg.DialFunc = func(ctx context.Context, _, _ string) (net.Conn, error) {
		dialer := net.Dialer{Timeout: 5 * time.Second}
		return dialer.DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.FormatUint(options.LocalPort, 10)))
	}
	cfg.RuntimeParams = map[string]string{"statement_timeout": "15000", "lock_timeout": "5000", "idle_in_transaction_session_timeout": "15000", "application_name": "helivanta-development-bootstrap"}
	return cfg, nil
}

type secretDocument struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	DBName   string `json:"dbname"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func ensureCredential(ctx context.Context, manager *secretsmanager.Client, suffix, username string) (string, error) {
	name := "helivanta/development/" + suffix
	metadata, err := manager.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: aws.String(name)})
	if err == nil {
		return existingCredential(ctx, manager, name, username, metadata)
	}
	var absent *secrettypes.ResourceNotFoundException
	if !errors.As(err, &absent) {
		return "", errors.New("awsdevdb: product credential discovery unavailable")
	}
	entropy := make([]byte, 32)
	if _, err := rand.Read(entropy); err != nil {
		return "", errors.New("awsdevdb: credential entropy unavailable")
	}
	password := base64.RawURLEncoding.EncodeToString(entropy)
	raw, err := json.Marshal(secretDocument{Host: sharedHost, Port: 5432, DBName: Database, Username: username, Password: password}) // #nosec G117 -- Serialized only into scoped Secrets Manager, never logs or task reports.
	if err != nil {
		return "", errors.New("awsdevdb: product credential serialization unavailable")
	}
	created, err := manager.CreateSecret(ctx, &secretsmanager.CreateSecretInput{Name: aws.String(name), SecretString: aws.String(string(raw)), Tags: []secrettypes.Tag{
		{Key: aws.String("Product"), Value: aws.String("helivanta")}, {Key: aws.String("Environment"), Value: aws.String("development")}, {Key: aws.String("ManagedBy"), Value: aws.String("helivanta-development-bootstrap")},
	}})
	if err != nil || created == nil || aws.ToString(created.Name) != name || !productSecretARN(aws.ToString(created.ARN), name) {
		return "", errors.New("awsdevdb: credential creation uncertain; inspect managed metadata before retry, no SQL applied")
	}
	return password, nil
}

func productSecretARN(arn, name string) bool {
	suffix, ok := strings.CutPrefix(arn, "arn:aws:secretsmanager:"+region+":"+account+":secret:"+name+"-")
	if !ok || len(suffix) != 6 {
		return false
	}
	for _, c := range suffix {
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func readExistingCredential(ctx context.Context, manager *secretsmanager.Client, suffix, username string) (string, error) {
	name := "helivanta/development/" + suffix
	metadata, err := manager.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: aws.String(name)})
	if err != nil {
		return "", errors.New("awsdevdb: existing schema credential unavailable; no creation or rotation permitted")
	}
	return existingCredential(ctx, manager, name, username, metadata)
}

func existingCredential(ctx context.Context, manager *secretsmanager.Client, name, username string, metadata *secretsmanager.DescribeSecretOutput) (string, error) {
	if metadata == nil || metadata.DeletedDate != nil || aws.ToString(metadata.Name) != name || !productSecretARN(aws.ToString(metadata.ARN), name) {
		return "", errors.New("awsdevdb: product credential metadata unavailable")
	}
	tags := make(map[string]string)
	for _, tag := range metadata.Tags {
		tags[aws.ToString(tag.Key)] = aws.ToString(tag.Value)
	}
	if tags["Product"] != "helivanta" || tags["Environment"] != "development" || tags["ManagedBy"] != "helivanta-development-bootstrap" {
		return "", errors.New("awsdevdb: refusing to adopt an unmanaged product credential")
	}
	value, err := manager.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: metadata.ARN, VersionStage: aws.String("AWSCURRENT")})
	if err != nil || value == nil || value.SecretString == nil || aws.ToString(value.ARN) != aws.ToString(metadata.ARN) || len(*value.SecretString) > 65536 || !slices.Contains(value.VersionStages, "AWSCURRENT") {
		return "", errors.New("awsdevdb: existing product credential unavailable; no rotation performed")
	}
	var doc secretDocument
	if json.Unmarshal([]byte(*value.SecretString), &doc) != nil || doc.Host != sharedHost || doc.Port != 5432 || doc.DBName != Database || doc.Username != username || len(doc.Password) < 32 || len(doc.Password) > 256 {
		return "", errors.New("awsdevdb: existing product credential target mismatch")
	}
	return doc.Password, nil
}
