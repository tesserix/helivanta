package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"testing"

	awsevents "github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambdacontext"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/pkg/events"
)

func TestScheduledDispatcherRefusesForeignInvocationBeforeWork(t *testing.T) {
	calls := 0
	handler := scheduledHandler(func(context.Context) (events.DispatchResult, error) {
		calls++
		return events.DispatchResult{Claimed: 2, Published: 2}, nil
	})
	ctx := lambdacontext.NewContext(t.Context(), &lambdacontext.LambdaContext{InvokedFunctionArn: dispatcherARN})
	event := awsevents.CloudWatchEvent{Source: "aws.events", DetailType: "Scheduled Event", AccountID: awsAccount, Region: awsRegion, Resources: []string{scheduleARN}, Detail: json.RawMessage(`{}`)}
	result, err := handler(ctx, event)
	require.NoError(t, err)
	require.Equal(t, 2, result.Published)
	require.Equal(t, 1, calls)
	for _, mutate := range []func(*awsevents.CloudWatchEvent){
		func(e *awsevents.CloudWatchEvent) { e.Source = "untrusted" },
		func(e *awsevents.CloudWatchEvent) { e.DetailType = "custom" },
		func(e *awsevents.CloudWatchEvent) { e.AccountID = "000000000000" },
		func(e *awsevents.CloudWatchEvent) { e.Region = "us-east-1" },
		func(e *awsevents.CloudWatchEvent) { e.Resources = []string{scheduleARN + "-foreign"} },
		func(e *awsevents.CloudWatchEvent) { e.Resources = append(e.Resources, scheduleARN) },
		func(e *awsevents.CloudWatchEvent) { e.Detail = json.RawMessage(`{"command":"synthetic"}`) },
	} {
		bad := event
		bad.Resources = append([]string(nil), event.Resources...)
		mutate(&bad)
		_, err := handler(ctx, bad)
		require.Error(t, err)
	}
	for _, bad := range []context.Context{
		t.Context(),
		lambdacontext.NewContext(t.Context(), &lambdacontext.LambdaContext{InvokedFunctionArn: dispatcherARN + "-foreign"}),
	} {
		_, err := handler(bad, event)
		require.Error(t, err)
	}
	require.Equal(t, 1, calls, "invalid invocations must not read credentials or claim work")

	failed := scheduledHandler(func(context.Context) (events.DispatchResult, error) {
		return events.DispatchResult{}, errors.New("synthetic-private-database-response")
	})
	_, err = failed(ctx, event)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "synthetic-private-database-response")
	panicked := scheduledHandler(func(context.Context) (events.DispatchResult, error) {
		panic("synthetic-private-panic")
	})
	_, err = panicked(ctx, event)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "synthetic-private-panic")
}

func TestConfigurationRejectsWrongDevelopmentBindingsBeforeAWSAccess(t *testing.T) {
	base := map[string]string{
		"AWS_REGION": awsRegion, "AWS_LAMBDA_FUNCTION_NAME": "helivanta-development-outbox-dispatcher",
		"HELIVANTA_OUTBOX_DATABASE_SECRET_ARN": "arn:aws:secretsmanager:ap-south-1:737498657979:secret:helivanta/development/outbox-Ab12Cd",
	}
	for field, value := range map[string]string{
		"AWS_REGION": "us-east-1", "AWS_LAMBDA_FUNCTION_NAME": "helivanta-production-outbox-dispatcher",
		"HELIVANTA_OUTBOX_DATABASE_SECRET_ARN": "arn:aws:secretsmanager:ap-south-1:737498657979:secret:another-product-Ab12Cd",
	} {
		_, err := configuredHandler(func(key string) string {
			if key == field {
				return value
			}
			return base[key]
		})
		require.Error(t, err)
	}
}

func TestDatabaseSecretPinsFreshSharedDevAndVerifiesTLS(t *testing.T) {
	secret := map[string]any{"host": sharedHost, "port": 5432, "dbname": "helivanta_development", "username": "helivanta_outbox_dispatcher", "password": "synthetic@: /credential"}
	raw, err := json.Marshal(secret)
	require.NoError(t, err)
	dsn, err := databaseDSN(raw)
	require.NoError(t, err)
	parsed, err := url.Parse(dsn)
	require.NoError(t, err)
	require.Equal(t, sharedHost+":5432", parsed.Host)
	require.Equal(t, "/helivanta_development", parsed.Path)
	password, set := parsed.User.Password()
	require.True(t, set)
	require.Equal(t, secret["password"], password)
	require.Equal(t, "verify-full", parsed.Query().Get("sslmode"))
	require.Equal(t, "/var/task/rds-ap-south-1-bundle.pem", parsed.Query().Get("sslrootcert"))
	for field, wrong := range map[string]any{"host": "production.example", "port": 5433, "dbname": "postgres", "username": "postgres", "password": ""} {
		copy := make(map[string]any, len(secret))
		for key, value := range secret {
			copy[key] = value
		}
		copy[field] = wrong
		raw, err := json.Marshal(copy)
		require.NoError(t, err)
		_, err = databaseDSN(raw)
		require.Error(t, err, field)
		require.NotContains(t, err.Error(), "synthetic@")
	}
	for _, raw := range [][]byte{nil, []byte(`{`), []byte(`null`), make([]byte, 65537)} {
		_, err := databaseDSN(raw)
		require.Error(t, err)
	}
}
