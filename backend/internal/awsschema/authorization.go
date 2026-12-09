package awsschema

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"

	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/release"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type DatabaseAuthorizationPlan struct {
	MigrationID      string `json:"migration_id"`
	SchemaSHA256     string `json:"schema_sha256"`
	CheckpointSHA256 string `json:"checkpoint_sha256"`
	BeforeMigrations int    `json:"before_migrations"`
	AfterMigrations  int    `json:"after_migrations"`
	UserRelations    int    `json:"user_relations"`
}

type DatabaseAuthorizationState struct {
	Installed     bool `json:"installed"`
	LedgerEntries int  `json:"ledger_entries"`
	ForcedRLS     bool `json:"forced_rls"`
	PolicyPresent bool `json:"policy_present"`
	IndexReady    bool `json:"index_ready"`
}

func databaseAuthorizationBaseline() ([]string, []string, error) {
	migrations, directed, manifest, err := canonical()
	if err != nil || manifest.Migrations != 408 || manifest.SHA256 != "8a46cb72a70038a51b9c55fd2a2d4e6516519afb2118bb7f420cbfd0ab1a5c90" ||
		release.DatabaseSchemaSHA256() != "e4e9156a6a992ae1017d9add274fc4f8532782a235b00aefd73f963fca4d8466" {
		return nil, nil, errors.New("awsschema: authorization baseline source changed")
	}
	ids := make([]string, 0, 409)
	for _, m := range append(migrations, release.DatabaseMigrations()...) {
		ids = append(ids, m.ID)
	}
	slices.Sort(ids)
	return ids, directed, nil
}

// DescribeDatabaseAuthorization binds only the completed application and release-policy checkpoint.
func DescribeDatabaseAuthorization() (DatabaseAuthorizationPlan, error) {
	ids, _, err := databaseAuthorizationBaseline()
	if err != nil {
		return DatabaseAuthorizationPlan{}, err
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return DatabaseAuthorizationPlan{}, errors.New("awsschema: authorization checkpoint encoding unavailable")
	}
	sum := sha256.Sum256(raw)
	return DatabaseAuthorizationPlan{
		MigrationID: iam.DatabaseAuthorizationMigration().ID, SchemaSHA256: iam.DatabaseAuthorizationSchemaSHA256(),
		CheckpointSHA256: hex.EncodeToString(sum[:]), BeforeMigrations: len(ids), AfterMigrations: len(ids) + 1, UserRelations: 543,
	}, nil
}

// InspectDatabaseAuthorization reads only schema metadata through the existing operator connection set.
func InspectDatabaseAuthorization(ctx context.Context, db *tenantdb.DB) (DatabaseAuthorizationState, error) {
	var state DatabaseAuthorizationState
	if db == nil {
		return state, errors.New("awsschema: authorization connection unavailable")
	}
	ids, _, err := databaseAuthorizationBaseline()
	if err != nil {
		return state, err
	}
	var ledger []string
	err = db.WithSystem(ctx, func(tx *gorm.DB) error {
		if err := tx.Table("schema_migrations").Order(`id COLLATE "C"`).Limit(len(ids)+2).Pluck("id", &ledger).Error; err != nil {
			return err
		}
		return tx.Raw(`SELECT c.relrowsecurity AND c.relforcerowsecurity AS forced_rls,
		 EXISTS(SELECT 1 FROM pg_policy p WHERE p.polrelid=c.oid AND p.polname='iam_subject_role_discovery'
		  AND p.polcmd='r' AND p.polpermissive AND p.polwithcheck IS NULL
		  AND p.polroles=ARRAY[(SELECT oid FROM pg_roles WHERE rolname='hms_app')]
		  AND pg_get_expr(p.polqual,p.polrelid)=$iam_discovery$(subject = NULLIF(current_setting('app.iam_discovery_subject'::text, true), ''::text))$iam_discovery$) AS policy_present,
		 EXISTS(SELECT 1 FROM pg_index i JOIN pg_class x ON x.oid=i.indexrelid JOIN pg_namespace n ON n.oid=x.relnamespace
		  WHERE i.indrelid=c.oid AND i.indisvalid AND i.indisready AND i.indnkeyatts=2 AND i.indpred IS NULL AND i.indexprs IS NULL
		  AND i.indkey[0]=(SELECT attnum FROM pg_attribute WHERE attrelid=c.oid AND attname='subject')
		  AND i.indkey[1]=(SELECT attnum FROM pg_attribute WHERE attrelid=c.oid AND attname='tenant_id')
		  AND n.nspname='public' AND x.relname='iam_members_subject_tenant_idx') AS index_ready
		 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relname='iam_members'`).Scan(&state).Error
	})
	if err != nil {
		return state, errors.New("awsschema: authorization catalog inspection unavailable")
	}
	state.LedgerEntries = len(ledger)
	if !slices.Equal(ledger, ids) {
		complete := append(slices.Clone(ids), iam.DatabaseAuthorizationMigration().ID)
		slices.Sort(complete)
		if !slices.Equal(ledger, complete) {
			return state, errors.New("awsschema: authorization checkpoint changed")
		}
		state.Installed = true
	}
	if !state.ForcedRLS || state.PolicyPresent != state.Installed || state.IndexReady != state.Installed {
		return state, errors.New("awsschema: authorization catalog differs from its ledger")
	}
	return state, nil
}

// ApplyDatabaseAuthorization applies one reviewed policy/index migration under the session-affine checkpoint lock.
func ApplyDatabaseAuthorization(ctx context.Context, db *tenantdb.DB, approvedSHA256 string) (Result, error) {
	plan, err := DescribeDatabaseAuthorization()
	if err != nil {
		return Result{}, err
	}
	if approvedSHA256 != plan.SchemaSHA256 {
		return Result{}, errors.New("awsschema: authorization approval does not match this artifact")
	}
	if db == nil {
		return Result{}, errors.New("awsschema: authorization connection unavailable")
	}
	ids, directed, err := databaseAuthorizationBaseline()
	if err != nil {
		return Result{}, err
	}
	if err := db.MigrateFromCheckpoint(ctx, []tenantdb.Migration{iam.DatabaseAuthorizationMigration()}, ids, plan.UserRelations); err != nil {
		return Result{}, errors.New("awsschema: authorization migration refused or incomplete; preserve state for inspection")
	}
	state, err := InspectDatabaseAuthorization(ctx, db)
	if err != nil || !state.Installed {
		return Result{}, errors.New("awsschema: committed authorization schema requires inspection")
	}
	return verifyApplied(ctx, db, directed, Result{Manifest: Manifest{Migrations: 1, SHA256: plan.SchemaSHA256}})
}
