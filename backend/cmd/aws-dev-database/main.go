// Command aws-dev-database inspects or explicitly initializes the fresh shared-development database.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/tesserix/helivanta/internal/awsdevdb"
)

func main() {
	apply := flag.Bool("apply", false, "initialize only after approval of the reviewed fresh-database task")
	probe := flag.Bool("probe-roles", false, "run only the reviewed, always-rolled-back role capability probe")
	ca := flag.String("rds-ca", "../infra/aws/certs/rds-ap-south-1-bundle.pem", "verified AWS regional CA bundle")
	port := flag.Uint64("ssm-port", 16444, "local SSM forwarding port")
	flag.Parse()
	if *port < 1024 || *port > 65535 {
		slog.Error("invalid SSM forwarding port")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	report, err := awsdevdb.Run(ctx, awsdevdb.Options{Apply: *apply, ProbeRoles: *probe, Profile: "tesserix-development", LocalPort: *port, CAFile: *ca})
	if err != nil {
		slog.Error("development database task stopped", "reason", err.Error())
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		slog.Error("cannot write safe database report")
		os.Exit(1)
	}
}
