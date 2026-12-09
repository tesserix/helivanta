// Command account-api-lambda serves the explicitly limited Cognito development account surface.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-lambda-go/lambdaurl"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/jackc/pgx/v5"
	"github.com/tesserix/helivanta/internal/lambdahttp"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const sharedHost = "development-shared-postgres.cjyq4ycy6k97.ap-south-1.rds.amazonaws.com"

var errUnavailable = errors.New("account API: development identity unavailable")
var appSecretPattern = regexp.MustCompile(`^arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/database-app-[A-Za-z0-9]{6}$`)
var keySecretPattern = regexp.MustCompile(`^arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/account-handshake-[A-Za-z0-9]{6}$`)

func main() {
	handler, err := configuredHandler(os.Getenv)
	if err != nil {
		slog.Error("Development account configuration unavailable")
		os.Exit(1)
	}
	lambda.StartWithOptions(handler, lambdaurl.WithDetectContentType(true))
}
func configuredHandler(getenv func(string) string) (lambdahttp.Handler, error) {
	appARN, keyARN := getenv("HELIVANTA_ACCOUNT_DATABASE_SECRET_ARN"), getenv("HELIVANTA_ACCOUNT_HANDSHAKE_SECRET_ARN")
	if getenv("AWS_REGION") != "ap-south-1" || getenv("HELIVANTA_AWS_ACCOUNT_ID") != "737498657979" || getenv("HELIVANTA_ENV") != "aws-development-account" || getenv("AWS_LAMBDA_FUNCTION_NAME") != "helivanta-development-account-api" || getenv("HELIVANTA_GATEWAY_ROLE_ID") == "" || !appSecretPattern.MatchString(appARN) || !keySecretPattern.MatchString(keyARN) {
		return nil, errUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion("ap-south-1"), awsconfig.WithHTTPClient(client))
	if err != nil {
		return nil, errUnavailable
	}
	manager := secretsmanager.NewFromConfig(cfg, func(options *secretsmanager.Options) {
		options.BaseEndpoint = aws.String("https://secretsmanager.ap-south-1.amazonaws.com")
	})
	read := func(arn string) ([]byte, error) {
		result, readErr := manager.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(arn), VersionStage: aws.String("AWSCURRENT")})
		if readErr != nil || result == nil || aws.ToString(result.ARN) != arn || result.SecretString == nil || len(result.SecretBinary) != 0 || len(*result.SecretString) > 65536 {
			return nil, errUnavailable
		}
		return []byte(*result.SecretString), nil
	}
	credential, err := read(appARN)
	if err != nil {
		return nil, errUnavailable
	}
	config, err := databaseConfig(credential, "rds-ap-south-1-bundle.pem")
	if err != nil {
		return nil, errUnavailable
	}
	encoded, err := read(keyARN)
	if err != nil {
		return nil, errUnavailable
	}
	seed, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil || len(seed) != 32 {
		return nil, errUnavailable
	}
	db, err := tenantdb.OpenRequestConfig(ctx, config)
	if err != nil {
		return nil, errUnavailable
	}
	app, err := iam.NewDevelopmentAccountHandlers(ctx, iam.AccountDeps{DB: db, SigningSeed: seed, HTTPClient: client})
	if err != nil {
		_ = db.Close()
		return nil, errUnavailable
	}
	handler, err := lambdahttp.NewOwner(app, "737498657979", "ap-south-1", getenv("HELIVANTA_GATEWAY_ROLE_ID"), 16<<10)
	if err != nil {
		_ = db.Close()
		return nil, errUnavailable
	}
	return handler, nil
}
func databaseConfig(raw []byte, caPath string) (*pgx.ConnConfig, error) {
	var secret struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		DBName   string `json:"dbname"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) > 65536 || decoder.Decode(&secret) != nil || decoder.Decode(new(any)) != io.EOF || secret.Host != sharedHost || secret.Port != 5432 || secret.DBName != "helivanta_development" || secret.Username != "hms_app" || len(secret.Password) < 32 {
		return nil, errUnavailable
	}
	// #nosec G304 -- Runtime uses the fixed packaged CA; its SHA256 is pinned below.
	ca, err := os.ReadFile(caPath)
	if err != nil {
		return nil, errUnavailable
	}
	digest := sha256.Sum256(ca)
	if hex.EncodeToString(digest[:]) != "ca4a9dc14e06c3f84274eff3ffed0e5d4d3463141593e1159eb4a0904df6cd74" {
		return nil, errUnavailable
	}
	query := url.Values{"sslmode": {"verify-full"}, "sslrootcert": {caPath}, "connect_timeout": {"5"}, "statement_timeout": {"5000"}, "lock_timeout": {"3000"}, "idle_in_transaction_session_timeout": {"10000"}, "idle_session_timeout": {"30000"}, "application_name": {"helivanta-development-account"}}
	dsn := url.URL{Scheme: "postgres", Host: sharedHost + ":5432", Path: "/helivanta_development", User: url.UserPassword(secret.Username, secret.Password), RawQuery: query.Encode()}
	config, err := pgx.ParseConfig(dsn.String())
	if err != nil || config.TLSConfig == nil {
		return nil, errUnavailable
	}
	config.Fallbacks = nil
	config.TLSConfig.MinVersion = tls.VersionTLS12
	return config, nil
}
