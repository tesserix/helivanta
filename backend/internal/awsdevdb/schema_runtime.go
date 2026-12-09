package awsdevdb

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/jackc/pgx/v5"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// OpenSchemaRuntime authenticates only existing product app/owner secrets, with no credential creation path.
func OpenSchemaRuntime(ctx context.Context, options Options) (*tenantdb.DB, Report, error) {
	if options.ProbeRoles {
		return nil, Report{}, errors.New("awsdevdb: role probing is not a schema operation")
	}
	inspection := options
	inspection.Apply = false
	report, err := Run(ctx, inspection)
	if err != nil {
		return nil, report, err
	}
	if report.Plan.ExistingDatabases != 1 || report.Plan.ExistingRoles != len(roles) || report.Plan.ForeignPublicConnect != 0 {
		return nil, report, errors.New("awsdevdb: initialized product database preconditions changed")
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithSharedConfigProfile(options.Profile), awsconfig.WithRegion(region))
	if err != nil {
		return nil, report, errors.New("awsdevdb: schema workload identity unavailable")
	}
	manager := secretsmanager.NewFromConfig(cfg, func(o *secretsmanager.Options) {
		o.BaseEndpoint = aws.String("https://secretsmanager.ap-south-1.amazonaws.com")
	})
	owner, err := readExistingCredential(ctx, manager, "database-owner", "helivanta")
	if err != nil {
		return nil, report, err
	}
	app, err := readExistingCredential(ctx, manager, "database-app", "hms_app")
	if err != nil {
		return nil, report, err
	}
	ownerConfig, err := connectionConfig(options, "helivanta", owner)
	if err != nil {
		return nil, report, err
	}
	appConfig, err := connectionConfig(options, "hms_app", app)
	if err != nil {
		return nil, report, err
	}
	for _, config := range []*pgx.ConnConfig{ownerConfig, appConfig} {
		config.Database = Database
		config.RuntimeParams["application_name"] = "helivanta-development-schema"
		if !options.Apply {
			config.RuntimeParams["default_transaction_read_only"] = "on"
		}
	}
	db, err := tenantdb.OpenMigrationConfigs(ctx, appConfig, ownerConfig)
	if err != nil {
		return nil, report, errors.New("awsdevdb: scoped schema connections unavailable")
	}
	return db, report, nil
}
