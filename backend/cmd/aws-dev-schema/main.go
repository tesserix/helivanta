// Command aws-dev-schema inspects or applies a reviewed initial schema through verified development connections.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tesserix/helivanta/internal/awsdevdb"
	"github.com/tesserix/helivanta/internal/awsschema"
)

func main() {
	if err := run(); err != nil {
		slog.Error("development schema task stopped", "reason", err.Error())
		os.Exit(1)
	}
}

func run() (err error) {
	apply := flag.Bool("apply", false, "apply only the explicitly approved initial schema")
	expected := flag.String("expect-manifest", "", "approved exact migration manifest SHA256")
	checkpoint := flag.String("resume-checkpoint", "", "separately approved retained timeout checkpoint SHA256")
	manifestOnly := flag.Bool("manifest-only", false, "describe the canonical manifest without cloud or database access")
	port := flag.Uint64("ssm-port", 16444, "local SSM forwarding port")
	ca := flag.String("rds-ca", "../infra/aws/certs/rds-ap-south-1-bundle.pem", "verified regional RDS CA")
	flag.Parse()
	manifest, err := awsschema.Describe()
	if err != nil {
		return err
	}
	if *manifestOnly {
		if *apply || *checkpoint != "" {
			return errors.New("schema manifest-only mode cannot apply")
		}
		return json.NewEncoder(os.Stdout).Encode(manifest)
	}
	if *apply && *expected != manifest.SHA256 {
		return errors.New("schema reviewed manifest does not match this artifact")
	}
	if *checkpoint != "" {
		recovery, recoveryErr := awsschema.DescribeRecovery()
		if recoveryErr != nil {
			return recoveryErr
		}
		if !*apply || *checkpoint != recovery.SHA256 {
			return errors.New("schema continuation requires apply and the separately reviewed checkpoint")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	deadline := 5 * time.Minute
	if *checkpoint != "" {
		deadline = 15 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	db, target, err := awsdevdb.OpenSchemaRuntime(ctx, awsdevdb.Options{Profile: "tesserix-development", LocalPort: *port, CAFile: *ca, Apply: *apply})
	if err != nil {
		return err
	}
	defer func() {
		if db.Close() != nil {
			err = errors.New("schema connection cleanup unavailable")
		}
	}()
	result := awsschema.Result{Manifest: manifest}
	if *apply {
		if *checkpoint != "" {
			result, err = awsschema.ResumeAfterTimeout(ctx, db, *expected, *checkpoint)
		} else {
			result, err = awsschema.ApplyInitial(ctx, db, *expected)
		}
	} else {
		result.UserRelations, err = db.MigrationRelationCount(ctx)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Target awsdevdb.Report  `json:"target"`
		Schema awsschema.Result `json:"schema"`
	}{Target: target, Schema: result})
}
