// Package awsschema applies only the reviewed, canonical initial application schema.
package awsschema

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"

	"github.com/tesserix/helivanta/internal/bootstrap"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type Manifest struct {
	Migrations int    `json:"migration_count"`
	SHA256     string `json:"manifest_sha256"`
}

type Result struct {
	Manifest                   Manifest `json:"manifest"`
	Applied                    bool     `json:"applied"`
	UserRelations              int      `json:"user_relations"`
	RLSVerified                bool     `json:"rls_verified"`
	DirectedProvenanceVerified bool     `json:"directed_provenance_verified"`
}

type Recovery struct {
	AppliedMigrations   int    `json:"applied_migrations"`
	RemainingMigrations int    `json:"remaining_migrations"`
	UserRelations       int    `json:"user_relations"`
	SHA256              string `json:"ledger_sha256"`
}

const retainedMigrations = 357
const retainedRelations = 519
const retainedLedgerSHA256 = "2cedcf740641359d8e4e8aea8a2b9b8b6c52e9587a991b9da48109c6da275354"

func recoveryIDs(migrations []tenantdb.Migration) ([]string, error) {
	if len(migrations) <= retainedMigrations {
		return nil, errors.New("awsschema: retained checkpoint manifest unavailable")
	}
	ids := make([]string, retainedMigrations)
	for i, m := range migrations[:retainedMigrations] {
		ids[i] = m.ID
	}
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	raw, err := json.Marshal(sorted)
	if err != nil {
		return nil, errors.New("awsschema: retained checkpoint encoding unavailable")
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != retainedLedgerSHA256 {
		return nil, errors.New("awsschema: canonical prefix differs from retained checkpoint")
	}
	return ids, nil
}

// DescribeRecovery binds only the captured 2026-12-09 development timeout checkpoint.
func DescribeRecovery() (Recovery, error) {
	migrations, _, _, err := canonical()
	if err != nil {
		return Recovery{}, err
	}
	if _, err = recoveryIDs(migrations); err != nil {
		return Recovery{}, err
	}
	return Recovery{AppliedMigrations: retainedMigrations, RemainingMigrations: len(migrations) - retainedMigrations, UserRelations: retainedRelations, SHA256: retainedLedgerSHA256}, nil
}

// ResumeAfterTimeout verifies the reviewed prefix under the migration lock and applies only its remaining canonical suffix.
func ResumeAfterTimeout(ctx context.Context, db *tenantdb.DB, expectedManifest, expectedCheckpoint string) (result Result, err error) {
	migrations, directed, manifest, err := canonical()
	if err != nil {
		return result, err
	}
	result.Manifest = manifest
	if expectedManifest != manifest.SHA256 {
		return result, errors.New("awsschema: reviewed manifest does not match this artifact")
	}
	if expectedCheckpoint != retainedLedgerSHA256 {
		return result, errors.New("awsschema: reviewed checkpoint does not match the retained ledger")
	}
	ids, err := recoveryIDs(migrations)
	if err != nil {
		return result, err
	}
	if db == nil {
		return result, errors.New("awsschema: migration connection unavailable")
	}
	if err = db.MigrateFromCheckpoint(ctx, migrations[retainedMigrations:], ids, retainedRelations); err != nil {
		return result, errors.New("awsschema: forward continuation stopped; committed steps retained for inspection")
	}
	return verifyApplied(ctx, db, directed, result)
}

func canonical() ([]tenantdb.Migration, []string, Manifest, error) {
	registry, err := bootstrap.NewRegistry(nil, nil)
	if err != nil {
		return nil, nil, Manifest{}, errors.New("awsschema: canonical registry unavailable")
	}
	migrations := bootstrap.PlatformMigrations()
	for _, module := range registry.All() {
		migrations = append(migrations, module.Migrations()...)
	}
	seen := make(map[string]bool, len(migrations))
	for _, migration := range migrations {
		if migration.ID == "" || seen[migration.ID] {
			return nil, nil, Manifest{}, errors.New("awsschema: invalid canonical migration manifest")
		}
		seen[migration.ID] = true
	}
	raw, err := json.Marshal(migrations)
	if err != nil {
		return nil, nil, Manifest{}, errors.New("awsschema: manifest encoding unavailable")
	}
	digest := sha256.Sum256(raw)
	return migrations, registry.DirectedWriteTables(), Manifest{Migrations: len(migrations), SHA256: hex.EncodeToString(digest[:])}, nil
}

// Describe hashes the exact SQL and concurrent-index declarations without connecting to any service.
func Describe() (Manifest, error) {
	_, _, manifest, err := canonical()
	return manifest, err
}

// ApplyInitial refuses unreviewed digests and existing user relations; failures retain committed migration steps.
func ApplyInitial(ctx context.Context, db *tenantdb.DB, expectedDigest string) (result Result, err error) {
	migrations, directed, manifest, err := canonical()
	if err != nil {
		return result, err
	}
	result.Manifest = manifest
	if expectedDigest != manifest.SHA256 {
		return result, errors.New("awsschema: reviewed manifest does not match this artifact")
	}
	if db == nil {
		return result, errors.New("awsschema: migration connection unavailable")
	}
	count, err := db.MigrationRelationCount(ctx)
	if err != nil {
		return result, errors.New("awsschema: initial schema inspection unavailable")
	}
	if count != 0 {
		return result, errors.New("awsschema: initial schema requires an empty database; no reset or adoption permitted")
	}
	if err := db.Migrate(ctx, migrations); err != nil {
		return result, errors.New("awsschema: migration failed; committed steps retained, inspect before approved forward repair")
	}
	return verifyApplied(ctx, db, directed, result)
}

func verifyApplied(ctx context.Context, db *tenantdb.DB, directed []string, result Result) (Result, error) {
	bad, err := db.LintRLS(ctx)
	if err != nil || len(bad) != 0 {
		return result, errors.New("awsschema: RLS acceptance failed; preserve state for reviewed forward repair")
	}
	result.RLSVerified = true
	bad, err = db.LintDirectedProvenance(ctx, directed)
	if err != nil || len(bad) != 0 {
		return result, errors.New("awsschema: directed provenance acceptance failed; preserve state for reviewed forward repair")
	}
	result.DirectedProvenanceVerified = true
	count, err := db.MigrationRelationCount(ctx)
	if err != nil {
		return result, err
	}
	result.UserRelations = count
	result.Applied = true
	return result, nil
}
