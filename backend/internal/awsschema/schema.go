// Package awsschema applies only the reviewed, canonical initial application schema.
package awsschema

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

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
	result.UserRelations, err = db.MigrationRelationCount(ctx)
	if err != nil {
		return result, err
	}
	result.Applied = true
	return result, nil
}
