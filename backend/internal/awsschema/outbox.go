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
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const outboxPublicationSQL = `SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
GRANT SELECT, UPDATE ON TABLE public.outbox_events TO helivanta_outbox_dispatcher;`

type OutboxPublicationPlan struct {
	MigrationID      string `json:"migration_id"`
	SchemaSHA256     string `json:"schema_sha256"`
	CheckpointSHA256 string `json:"checkpoint_sha256"`
	BeforeMigrations int    `json:"before_migrations"`
	AfterMigrations  int    `json:"after_migrations"`
	UserRelations    int    `json:"user_relations"`
}

type OutboxPublicationState struct {
	Installed     bool `json:"installed"`
	LedgerEntries int  `json:"ledger_entries"`
	SelectGranted bool `json:"select_granted"`
	UpdateGranted bool `json:"update_granted"`
	RoleBounded   bool `json:"role_bounded"`
	OtherAccess   bool `json:"other_access"`
}

func outboxPublicationBaseline() ([]string, []string, error) {
	ids, directed, err := databaseAuthorizationBaseline()
	if err != nil {
		return nil, nil, err
	}
	if iam.DatabaseAuthorizationSchemaSHA256() != "a9cf190089668e036116390ed05d10413c76ab616a6c7050154ee6473b78426d" {
		return nil, nil, errors.New("awsschema: outbox authorization baseline changed")
	}
	ids = append(ids, iam.DatabaseAuthorizationMigration().ID)
	slices.Sort(ids)
	return ids, directed, nil
}

// DescribeOutboxPublication binds the publication-only grant to the completed 410-entry checkpoint.
func DescribeOutboxPublication() (OutboxPublicationPlan, error) {
	ids, _, err := outboxPublicationBaseline()
	if err != nil {
		return OutboxPublicationPlan{}, err
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return OutboxPublicationPlan{}, errors.New("awsschema: outbox checkpoint encoding unavailable")
	}
	checkpoint, schema := sha256.Sum256(raw), sha256.Sum256([]byte(outboxPublicationSQL))
	return OutboxPublicationPlan{
		MigrationID: "0001_aws_outbox_publication", SchemaSHA256: hex.EncodeToString(schema[:]),
		CheckpointSHA256: hex.EncodeToString(checkpoint[:]), BeforeMigrations: len(ids), AfterMigrations: len(ids) + 1,
		UserRelations: 543,
	}, nil
}

// InspectOutboxPublication checks effective privileges without reading or publishing business events.
func InspectOutboxPublication(ctx context.Context, db *tenantdb.DB) (OutboxPublicationState, error) {
	var state OutboxPublicationState
	if db == nil {
		return state, errors.New("awsschema: outbox connection unavailable")
	}
	plan, err := DescribeOutboxPublication()
	if err != nil {
		return state, err
	}
	ids, _, err := outboxPublicationBaseline()
	if err != nil {
		return state, err
	}
	var ledger []string
	err = db.WithSystem(ctx, func(tx *gorm.DB) error {
		if err := tx.Table("schema_migrations").Order(`id COLLATE "C"`).Limit(len(ids)+2).Pluck("id", &ledger).Error; err != nil {
			return err
		}
		result := tx.Raw(`SELECT
		 r.rolcanlogin AND r.rolbypassrls AND NOT(r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication)
		 AND r.rolconnlimit=1 AND NOT EXISTS(SELECT 1 FROM pg_auth_members WHERE member=r.oid)
		 AND NOT has_database_privilege(r.oid,current_database(),'CREATE')
		 AND NOT EXISTS(SELECT 1 FROM pg_namespace n WHERE n.nspname NOT IN('pg_catalog','information_schema')
		  AND n.nspname !~ '^pg_' AND has_schema_privilege(r.oid,n.oid,'CREATE')) AS role_bounded,
		 has_table_privilege(r.oid,'public.outbox_events','SELECT') AS select_granted,
		 has_table_privilege(r.oid,'public.outbox_events','UPDATE') AS update_granted,
		 (has_table_privilege(r.oid,'public.outbox_events','INSERT,DELETE,TRUNCATE,REFERENCES,TRIGGER')
		 OR has_any_column_privilege(r.oid,'public.outbox_events','INSERT,REFERENCES')
			 OR EXISTS(SELECT 1 FROM pg_class c CROSS JOIN LATERAL aclexplode(c.relacl) a
			  WHERE c.oid='public.outbox_events'::regclass AND a.grantee=r.oid AND a.is_grantable)
		 OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
		  WHERE n.nspname NOT IN('pg_catalog','information_schema') AND n.nspname !~ '^pg_'
		  AND c.relkind IN('r','p','f','v','m')
		  AND (pg_has_role(r.oid,c.relowner,'USAGE') OR
		   (NOT(n.nspname='public' AND c.relname='outbox_events') AND
		    (has_table_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
		     OR has_any_column_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,REFERENCES')))))
		 OR EXISTS(SELECT 1 FROM pg_default_acl d CROSS JOIN LATERAL aclexplode(d.defaclacl) a WHERE a.grantee=r.oid)) AS other_access
		 FROM pg_roles r WHERE r.rolname='helivanta_outbox_dispatcher'`).Scan(&state)
		if result.Error != nil || result.RowsAffected != 1 {
			return errors.New("outbox role inspection unavailable")
		}
		return nil
	})
	if err != nil {
		return state, errors.New("awsschema: outbox privilege inspection unavailable")
	}
	state.LedgerEntries = len(ledger)
	if !slices.Equal(ledger, ids) {
		complete := append(slices.Clone(ids), plan.MigrationID)
		slices.Sort(complete)
		if !slices.Equal(ledger, complete) {
			return state, errors.New("awsschema: outbox checkpoint changed")
		}
		state.Installed = true
	}
	if !state.RoleBounded || state.OtherAccess || state.SelectGranted != state.Installed || state.UpdateGranted != state.Installed {
		return state, errors.New("awsschema: outbox privileges differ from the approved checkpoint")
	}
	return state, nil
}

// ApplyOutboxPublication grants only outbox SELECT/UPDATE after exact checkpoint and privilege inspection.
func ApplyOutboxPublication(ctx context.Context, db *tenantdb.DB, approvedSHA256 string) (Result, error) {
	plan, err := DescribeOutboxPublication()
	if err != nil {
		return Result{}, err
	}
	if approvedSHA256 != plan.SchemaSHA256 {
		return Result{}, errors.New("awsschema: outbox approval does not match this artifact")
	}
	state, err := InspectOutboxPublication(ctx, db)
	if err != nil {
		return Result{}, err
	}
	if state.Installed {
		return Result{}, errors.New("awsschema: completed outbox grant cannot be replayed")
	}
	ids, directed, err := outboxPublicationBaseline()
	if err != nil {
		return Result{}, err
	}
	migration := tenantdb.Migration{ID: plan.MigrationID, SQL: outboxPublicationSQL}
	if err := db.MigrateFromCheckpoint(ctx, []tenantdb.Migration{migration}, ids, plan.UserRelations); err != nil {
		return Result{}, errors.New("awsschema: outbox grant refused or incomplete; preserve state for inspection")
	}
	state, err = InspectOutboxPublication(ctx, db)
	if err != nil || !state.Installed {
		return Result{}, errors.New("awsschema: committed outbox grant requires inspection")
	}
	return verifyApplied(ctx, db, directed, Result{Manifest: Manifest{Migrations: 1, SHA256: plan.SchemaSHA256}})
}
