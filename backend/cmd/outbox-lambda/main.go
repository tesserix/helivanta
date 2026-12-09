// Command outbox-lambda publishes committed development events without an HTTP or schema-owner runtime.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"time"

	awsevents "github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-lambda-go/lambdacontext"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/tesserix/helivanta/internal/bootstrap"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/logging"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const (
	awsAccount    = "737498657979"
	awsRegion     = "ap-south-1"
	dispatcherARN = "arn:aws:lambda:ap-south-1:737498657979:function:helivanta-development-outbox-dispatcher:live"
	scheduleARN   = "arn:aws:events:ap-south-1:737498657979:rule/helivanta-development-outbox-dispatcher"
	sharedHost    = "development-shared-postgres.cjyq4ycy6k97.ap-south-1.rds.amazonaws.com"
)

var errUnavailable = errors.New("outbox: development publication unavailable")
var secretARNPattern = regexp.MustCompile(`^arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/outbox-[A-Za-z0-9]{6}$`)

type handler func(context.Context, awsevents.CloudWatchEvent) (events.DispatchResult, error)

func main() {
	slog.SetDefault(logging.New("info"))
	configured, err := configuredHandler(os.Getenv)
	if err != nil {
		slog.Error("outbox Lambda configuration unavailable")
		os.Exit(1)
	}
	lambda.Start(configured)
}

func scheduledHandler(dispatch func(context.Context) (events.DispatchResult, error)) handler {
	return func(ctx context.Context, event awsevents.CloudWatchEvent) (result events.DispatchResult, err error) {
		defer func() {
			if recover() != nil {
				result, err = events.DispatchResult{}, errUnavailable
			}
		}()
		invocation, ok := lambdacontext.FromContext(ctx)
		if !ok || invocation.InvokedFunctionArn != dispatcherARN || event.Source != "aws.events" ||
			event.DetailType != "Scheduled Event" || event.AccountID != awsAccount || event.Region != awsRegion ||
			len(event.Resources) != 1 || event.Resources[0] != scheduleARN || !bytes.Equal(bytes.TrimSpace(event.Detail), []byte(`{}`)) {
			return result, errUnavailable
		}
		ctx, cancel := context.WithTimeout(ctx, 140*time.Second)
		defer cancel()
		result, err = dispatch(ctx)
		if err != nil {
			return result, errUnavailable
		}
		return result, nil
	}
}

func configuredHandler(getenv func(string) string) (handler, error) {
	secretARN := getenv("HELIVANTA_OUTBOX_DATABASE_SECRET_ARN")
	if getenv("AWS_REGION") != awsRegion || getenv("AWS_LAMBDA_FUNCTION_NAME") != "helivanta-development-outbox-dispatcher" || !secretARNPattern.MatchString(secretARN) {
		return nil, errUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(awsRegion))
	if err != nil {
		return nil, errUnavailable
	}
	registry, err := bootstrap.NewRegistry(nil, nil)
	if err != nil {
		return nil, errUnavailable
	}
	publisher, err := events.NewSNSPublisher(sns.NewFromConfig(cfg), "arn:aws:sns:ap-south-1:737498657979:helivanta-development-events", registry.DirectedSubjects()...)
	if err != nil {
		return nil, errUnavailable
	}
	manager := secretsmanager.NewFromConfig(cfg)
	return scheduledHandler(func(ctx context.Context) (result events.DispatchResult, err error) {
		secretCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		secret, err := manager.GetSecretValue(secretCtx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(secretARN), VersionStage: aws.String("AWSCURRENT")})
		cancel()
		if err != nil || secret == nil || aws.ToString(secret.ARN) != secretARN || secret.SecretString == nil || len(secret.SecretBinary) != 0 {
			return result, errUnavailable
		}
		dsn, err := databaseDSN([]byte(*secret.SecretString))
		if err != nil {
			return result, errUnavailable
		}
		store, err := tenantdb.OpenOutboxDispatcher(ctx, dsn)
		if err != nil {
			return result, errUnavailable
		}
		defer func() {
			if store.Close() != nil {
				err = errUnavailable
			}
		}()
		return events.DispatchSNS(ctx, store, publisher)
	}), nil
}

func databaseDSN(raw []byte) (string, error) {
	var secret struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		DBName   string `json:"dbname"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if len(raw) > 65536 || json.Unmarshal(raw, &secret) != nil || secret.Host != sharedHost || secret.Port != 5432 ||
		secret.DBName != "helivanta_development" || secret.Username != "helivanta_outbox_dispatcher" || len(secret.Password) == 0 || len(secret.Password) > 4096 {
		return "", errUnavailable
	}
	query := url.Values{
		"sslmode": {"verify-full"}, "sslrootcert": {"/var/task/rds-ap-south-1-bundle.pem"},
		"connect_timeout": {"5"}, "statement_timeout": {"10000"}, "lock_timeout": {"5000"},
		"idle_in_transaction_session_timeout": {"15000"}, "application_name": {"helivanta-development-outbox"},
	}
	dsn := url.URL{Scheme: "postgres", Host: sharedHost + ":5432", Path: "/helivanta_development", User: url.UserPassword(secret.Username, secret.Password), RawQuery: query.Encode()}
	return dsn.String(), nil
}
