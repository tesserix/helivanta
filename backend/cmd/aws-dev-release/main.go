// Command aws-dev-release plans explicitly approved development release-schema and operator policy actions.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/awsdevdb"
	"github.com/tesserix/helivanta/internal/awsschema"
	"github.com/tesserix/helivanta/internal/bootstrap"
	"github.com/tesserix/helivanta/internal/release"
	"gorm.io/gorm"
)

const initialManifest = "8a46cb72a70038a51b9c55fd2a2d4e6516519afb2118bb7f420cbfd0ab1a5c90"
const initialLedger = "7e546d7cf72c4247f8ec39ed5c96c9dd7319ab44ef466251087ec18bb9c93621"

type options struct {
	apply, initialize, manifestOnly                           bool
	schema, policyFile, expectedPolicy, commandID, reason, ca string
	version                                                   int64
	port                                                      uint64
}

func parseOptions(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("aws-dev-release", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&o.apply, "apply", false, "execute only the separately approved action")
	flags.BoolVar(&o.initialize, "initialize", false, "initialize disabled product release metadata after the completed application schema")
	flags.BoolVar(&o.manifestOnly, "manifest-only", false, "describe the release schema without cloud access")
	flags.StringVar(&o.schema, "expect-schema", "", "approved release SQL SHA256")
	flags.StringVar(&o.policyFile, "policy-file", "", "reviewed bounded policy JSON file")
	flags.StringVar(&o.expectedPolicy, "expect-policy", "", "approved normalized policy SHA256")
	flags.StringVar(&o.commandID, "command-id", "", "reviewed UUIDv7 operator command ID")
	flags.StringVar(&o.reason, "reason", "", "reviewed reason without personal or clinical information")
	flags.Int64Var(&o.version, "expect-version", 0, "reviewed current policy version")
	flags.Uint64Var(&o.port, "ssm-port", 16444, "local development SSM port")
	flags.StringVar(&o.ca, "rds-ca", "../infra/aws/certs/rds-ap-south-1-bundle.pem", "official regional RDS CA")
	bad := errors.New("invalid or unapproved development release action")
	if flags.Parse(args) != nil || flags.NArg() != 0 || o.port < 1024 || o.port > 65535 || o.initialize && o.policyFile != "" || o.manifestOnly && (o.apply || o.initialize || o.policyFile != "") {
		return o, bad
	}
	if o.apply && !o.initialize && o.policyFile == "" {
		return o, bad
	}
	if o.initialize && o.apply && o.schema != release.DatabaseSchemaSHA256() {
		return o, bad
	}
	if o.policyFile != "" {
		id, err := uuid.Parse(o.commandID)
		if err != nil || id.String() != o.commandID || id.Version() != 7 || id.Variant() != uuid.RFC4122 || o.version < 1 || strings.TrimSpace(o.reason) == "" || len(o.reason) > 500 || o.apply && len(o.expectedPolicy) != 64 {
			return o, bad
		}
	} else if o.commandID != "" || o.version != 0 || o.reason != "" || o.expectedPolicy != "" {
		return o, bad
	}
	return o, nil
}

func baseMigrationIDs() ([]string, error) {
	manifest, err := awsschema.Describe()
	if err != nil || manifest.Migrations != 408 || manifest.SHA256 != initialManifest {
		return nil, errors.New("release schema baseline source changed")
	}
	registry, err := bootstrap.NewRegistry(nil, nil)
	if err != nil {
		return nil, errors.New("release baseline registry unavailable")
	}
	migrations := bootstrap.PlatformMigrations()
	for _, module := range registry.All() {
		migrations = append(migrations, module.Migrations()...)
	}
	ids := make([]string, len(migrations))
	for i, m := range migrations {
		ids[i] = m.ID
	}
	slices.Sort(ids)
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, errors.New("release baseline encoding unavailable")
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != initialLedger {
		return nil, errors.New("release baseline ledger changed")
	}
	return ids, nil
}

func operatorIdentity(ctx context.Context) (string, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithSharedConfigProfile("tesserix-development"), awsconfig.WithRegion("ap-south-1"))
	if err != nil {
		return "", errors.New("release operator identity unavailable")
	}
	identity, err := sts.NewFromConfig(cfg, func(o *sts.Options) { o.BaseEndpoint = aws.String("https://sts.ap-south-1.amazonaws.com") }).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil || identity == nil || aws.ToString(identity.Account) != "737498657979" || !strings.HasPrefix(aws.ToString(identity.Arn), "arn:aws:sts::737498657979:assumed-role/AWSReservedSSO_Admin_56a02e9015b54225/") {
		return "", errors.New("release operator requires the verified development administrator")
	}
	return aws.ToString(identity.Arn), nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("development release task stopped", "reason", err.Error())
		os.Exit(1)
	}
}

func run(args []string) (err error) {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	ids, err := baseMigrationIDs()
	if err != nil {
		return err
	}
	if o.manifestOnly {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"release_schema_sha256": release.DatabaseSchemaSHA256(), "baseline_migrations": len(ids), "baseline_ledger_sha256": initialLedger, "initialized_values": "disabled"})
	}
	var policy release.DatabasePolicy
	var policySHA string
	if o.policyFile != "" {
		file, readErr := os.Open(o.policyFile) // #nosec G304 -- Operator-chosen reviewed input, not an HTTP path.
		if readErr != nil {
			return errors.New("reviewed release policy file unavailable")
		}
		raw, readErr := io.ReadAll(io.LimitReader(file, 262145))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil {
			return errors.New("reviewed release policy file unavailable")
		}
		policy, err = release.DecodeDatabasePolicy(raw)
		if err != nil {
			return err
		}
		normalized, encodeErr := json.Marshal(policy)
		if encodeErr != nil {
			return errors.New("reviewed release policy encoding unavailable")
		}
		digest := sha256.Sum256(normalized)
		policySHA = hex.EncodeToString(digest[:])
		if o.apply && o.expectedPolicy != policySHA {
			return errors.New("reviewed release policy digest does not match")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	actor, err := operatorIdentity(ctx)
	if err != nil {
		return err
	}
	db, target, err := awsdevdb.OpenSchemaRuntime(ctx, awsdevdb.Options{Profile: "tesserix-development", LocalPort: o.port, CAFile: o.ca, Apply: o.apply})
	if err != nil {
		return err
	}
	defer func() {
		if db.Close() != nil {
			err = errors.New("release database cleanup unavailable")
		}
	}()
	relations, err := db.MigrationRelationCount(ctx)
	if err != nil {
		return err
	}
	var version int64
	if o.initialize && o.apply {
		if err = db.MigrateFromCheckpoint(ctx, release.DatabaseMigrations(), ids, 541); err != nil {
			return errors.New("release schema initialization refused or incomplete; retain state for inspection")
		}
		bad, lintErr := db.LintRLS(ctx)
		if lintErr != nil || len(bad) != 0 {
			return errors.New("release schema security acceptance unavailable")
		}
		relations, err = db.MigrationRelationCount(ctx)
		if err != nil {
			return err
		}
	}
	rawState, version, readErr := db.ReadReleasePolicy(ctx, "development")
	if o.initialize && o.apply {
		initial, decodeErr := release.DecodeDatabasePolicy(rawState)
		if readErr != nil || decodeErr != nil || version != 1 || len(initial.Values) != 0 || initial.Pilot != nil || relations != 543 {
			return errors.New("release schema postconditions unavailable; retain committed state for inspection")
		}
	}
	if o.policyFile != "" && readErr != nil {
		return errors.New("release policy initialization must be accepted before an operator change")
	}
	if o.policyFile != "" && o.apply {
		id, parseErr := uuid.Parse(o.commandID)
		if parseErr != nil {
			return errors.New("release command identity unavailable")
		}
		var receiptVersion int64
		err = db.WithAdmin(ctx, func(tx *gorm.DB) error {
			var writeErr error
			receiptVersion, writeErr = release.ChangeDatabasePolicy(ctx, tx, "development", release.PolicyChange{CommandID: id, ExpectedVersion: o.version, Actor: actor, Reason: o.reason, Policy: policy})
			return writeErr
		})
		if err != nil {
			return err
		}
		_, version, err = db.ReadReleasePolicy(ctx, "development")
		if err != nil {
			return errors.New("release command committed; current snapshot verification unavailable")
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"target": target, "release_schema_sha256": release.DatabaseSchemaSHA256(), "policy_sha256": policySHA, "user_relations": relations, "policy_available": true, "policy_version": version, "command_version": receiptVersion, "applied": true})
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"target": target, "release_schema_sha256": release.DatabaseSchemaSHA256(), "policy_sha256": policySHA, "user_relations": relations, "policy_available": readErr == nil, "policy_version": version, "applied": o.apply})
}
