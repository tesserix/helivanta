// Command aws-dev-authorization inspects or applies the separately approved development IAM policy migration.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tesserix/helivanta/internal/awsdevdb"
	"github.com/tesserix/helivanta/internal/awsschema"
	"github.com/tesserix/helivanta/internal/modules/iam"
)

type options struct {
	apply, manifestOnly bool
	expected, ca        string
	port                uint64
}

func parseOptions(args []string) (options, error) {
	var o options
	f := flag.NewFlagSet("aws-dev-authorization", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.BoolVar(&o.apply, "apply", false, "apply only the separately approved IAM policy/index migration")
	f.BoolVar(&o.manifestOnly, "manifest-only", false, "describe the exact schema without AWS or database access")
	f.StringVar(&o.expected, "expect-schema", "", "approved SQL SHA256")
	f.StringVar(&o.ca, "rds-ca", "../infra/aws/certs/rds-ap-south-1-bundle.pem", "verified regional RDS CA")
	f.Uint64Var(&o.port, "ssm-port", 16444, "existing development SSM forwarding port")
	if f.Parse(args) != nil || f.NArg() != 0 || o.port < 1024 || o.port > 65535 ||
		o.manifestOnly && (o.apply || o.expected != "") ||
		o.apply && o.expected != iam.DatabaseAuthorizationSchemaSHA256() ||
		o.expected != "" && o.expected != iam.DatabaseAuthorizationSchemaSHA256() {
		return o, errors.New("invalid or unapproved development authorization action")
	}
	return o, nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		slog.Error("development authorization task stopped", "reason", err.Error())
		os.Exit(1)
	}
}

func run(args []string, output io.Writer) (err error) {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	plan, err := awsschema.DescribeDatabaseAuthorization()
	if err != nil {
		return err
	}
	if o.manifestOnly {
		return json.NewEncoder(output).Encode(plan)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	db, target, err := awsdevdb.OpenSchemaRuntime(ctx, awsdevdb.Options{
		Profile: "tesserix-development", LocalPort: o.port, CAFile: o.ca, Apply: o.apply,
	})
	if err != nil {
		return err
	}
	defer func() {
		if db.Close() != nil {
			err = errors.New("authorization task database cleanup unavailable")
		}
	}()
	state, err := awsschema.InspectDatabaseAuthorization(ctx, db)
	if err != nil {
		return err
	}
	relations, err := db.MigrationRelationCount(ctx)
	if err != nil || relations != plan.UserRelations {
		return errors.New("authorization task relation checkpoint changed")
	}
	if o.apply {
		if _, err = awsschema.ApplyDatabaseAuthorization(ctx, db, o.expected); err != nil {
			return err
		}
		state, err = awsschema.InspectDatabaseAuthorization(ctx, db)
		if err != nil {
			return err
		}
	}
	return json.NewEncoder(output).Encode(struct {
		Target  awsdevdb.Report                      `json:"target"`
		Plan    awsschema.DatabaseAuthorizationPlan  `json:"plan"`
		State   awsschema.DatabaseAuthorizationState `json:"state"`
		Applied bool                                 `json:"applied"`
	}{Target: target, Plan: plan, State: state, Applied: o.apply})
}
