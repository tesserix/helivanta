// Package awsdevdb prepares Helivanta's fresh database without adopting existing data or roles.
package awsdevdb

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xdg-go/scram"
)

const Database = "helivanta_development"

var errNotFresh = errors.New("awsdevdb: database or reserved roles exist; no reset or adoption is permitted")

type roleSpec struct{ name, attributes string }

var roles = [...]roleSpec{
	{"helivanta", "LOGIN NOBYPASSRLS CONNECTION LIMIT 2"},
	{"hms_app", "LOGIN NOBYPASSRLS CONNECTION LIMIT 2"},
	{"helivanta_outbox_dispatcher", "LOGIN BYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_system", "NOLOGIN BYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_privacy_worker", "NOLOGIN NOBYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_emergency_worker", "NOLOGIN NOBYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_document_worker", "NOLOGIN NOBYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_practitioner_evidence_worker", "NOLOGIN NOBYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_supply_evidence_worker", "NOLOGIN NOBYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_pharmacy_evidence_worker", "NOLOGIN NOBYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_drug_stager", "NOLOGIN NOBYPASSRLS CONNECTION LIMIT 1"},
	{"helivanta_drug_approver", "NOLOGIN NOBYPASSRLS CONNECTION LIMIT 1"},
}

type Passwords struct{ owner, app, outbox string }

func NewPasswords(owner, app, outbox string) (Passwords, error) {
	for _, password := range []string{owner, app, outbox} {
		if len(password) < 32 || len(password) > 256 {
			return Passwords{}, errors.New("awsdevdb: invalid credential shape")
		}
	}
	if owner == app || owner == outbox || app == outbox {
		return Passwords{}, errors.New("awsdevdb: credentials must be independent")
	}
	return Passwords{owner: owner, app: app, outbox: outbox}, nil
}

type Plan struct {
	Fresh                bool `json:"fresh"`
	ExistingDatabases    int  `json:"existing_databases"`
	ExistingRoles        int  `json:"existing_roles"`
	ForeignPublicConnect int  `json:"foreign_public_connect_databases"`
}

func RoleNames() []string {
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, role.name)
	}
	return names
}

// ProbeRoles always rolls back its random, non-login role; it never initializes a database.
func ProbeRoles(ctx context.Context, admin *pgx.Conn) error {
	plan, err := Inspect(ctx, admin)
	if err != nil {
		return err
	}
	if !plan.Fresh {
		return errNotFresh
	}
	tx, err := admin.Begin(ctx)
	if err != nil {
		return errors.New("awsdevdb: managed role probe unavailable")
	}
	name := "helivanta_role_probe_" + rand.Text()
	_, probeErr := tx.Exec(ctx, "CREATE ROLE "+pgx.Identifier{name}.Sanitize()+" NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOINHERIT BYPASSRLS")
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := tx.Rollback(cleanup); err != nil {
		return errors.New("awsdevdb: role probe rollback unverified; stop before initialization")
	}
	if probeErr != nil {
		return errors.New("awsdevdb: managed BYPASSRLS creation unavailable; no initialization permitted")
	}
	var remaining bool
	if err := admin.QueryRow(cleanup, `SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=$1)`, name).Scan(&remaining); err != nil || remaining {
		return errors.New("awsdevdb: role probe cleanup unverified; stop before initialization")
	}
	return nil
}

func Inspect(ctx context.Context, admin *pgx.Conn) (Plan, error) {
	var plan Plan
	var ready bool
	if err := admin.QueryRow(ctx, `SELECT current_database()='postgres' AND rolcreatedb AND rolcreaterole FROM pg_roles WHERE rolname=current_user`).Scan(&ready); err != nil || !ready {
		return plan, errors.New("awsdevdb: bootstrap identity unavailable")
	}
	names := append(RoleNames(), "hms_owner")
	if err := admin.QueryRow(ctx, `SELECT
	 (SELECT count(*) FROM pg_database WHERE datname LIKE 'helivanta%'),
	 (SELECT count(*) FROM pg_roles WHERE rolname=ANY($1)),
	 (SELECT count(DISTINCT d.oid) FROM pg_database d CROSS JOIN LATERAL aclexplode(coalesce(d.datacl,acldefault('d',d.datdba))) a
	  WHERE NOT d.datistemplate AND d.datallowconn AND d.datname NOT IN('postgres','rdsadmin') AND d.datname<>$2
	  AND a.grantee=0 AND a.privilege_type='CONNECT')`, names, Database).Scan(&plan.ExistingDatabases, &plan.ExistingRoles, &plan.ForeignPublicConnect); err != nil {
		return plan, errors.New("awsdevdb: catalog inspection unavailable")
	}
	plan.Fresh = plan.ExistingDatabases == 0 && plan.ExistingRoles == 0
	return plan, nil
}

func Initialize(ctx context.Context, admin *pgx.Conn, passwords Passwords) (err error) {
	if _, err := NewPasswords(passwords.owner, passwords.app, passwords.outbox); err != nil {
		return err
	}
	var locked bool
	if err := admin.QueryRow(ctx, `SELECT pg_try_advisory_lock(1212501065,1)`).Scan(&locked); err != nil || !locked {
		return errors.New("awsdevdb: another bootstrap is active or lock unavailable")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, unlockErr := admin.Exec(cleanup, `SELECT pg_advisory_unlock(1212501065,1)`); unlockErr != nil {
			err = errors.New("awsdevdb: bootstrap lock cleanup unavailable")
		}
	}()
	plan, err := Inspect(ctx, admin)
	if err != nil {
		return err
	}
	if !plan.Fresh {
		return errNotFresh
	}
	if plan.ForeignPublicConnect != 0 {
		return errors.New("awsdevdb: foreign product PUBLIC CONNECT must be resolved by its owner before creating new logins")
	}
	var adminName string
	if err := admin.QueryRow(ctx, `SELECT current_user`).Scan(&adminName); err != nil {
		return errors.New("awsdevdb: bootstrap identity unavailable")
	}
	if err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		for _, role := range roles {
			password := ""
			switch role.name {
			case "helivanta":
				password = passwords.owner
			case "hms_app":
				password = passwords.app
			case "helivanta_outbox_dispatcher":
				password = passwords.outbox
			}
			format := "CREATE ROLE %I NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOINHERIT " + role.attributes
			var statement string
			if password != "" {
				verifier, err := passwordVerifier(role.name, password)
				if err != nil {
					return err
				}
				if err := tx.QueryRow(ctx, `SELECT format($1,$2::text,$3::text)`, format+" PASSWORD %L", role.name, verifier).Scan(&statement); err != nil {
					return err
				}
			} else if err := tx.QueryRow(ctx, `SELECT format($1,$2::text)`, format, role.name).Scan(&statement); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, statement); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "GRANT helivanta TO "+pgx.Identifier{adminName}.Sanitize()+" WITH INHERIT FALSE, SET TRUE")
		return err
	}); err != nil {
		return errors.New("awsdevdb: role transaction unavailable; commit may be uncertain, inspect before retry")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, revokeErr := admin.Exec(cleanup, "REVOKE helivanta FROM "+pgx.Identifier{adminName}.Sanitize()); revokeErr != nil {
			err = errors.New("awsdevdb: temporary migration-owner membership cleanup unavailable")
		}
	}()
	if _, err := admin.Exec(ctx, `CREATE DATABASE helivanta_development WITH OWNER helivanta TEMPLATE template0 ENCODING 'UTF8' CONNECTION LIMIT 8 ALLOW_CONNECTIONS false`); err != nil {
		return errors.New("awsdevdb: database creation unavailable; roles retained, inspect before recovery")
	}
	if err := pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL ROLE helivanta; REVOKE ALL ON DATABASE helivanta_development FROM PUBLIC`); err != nil {
			return err
		}
		for _, role := range roles {
			if _, err := tx.Exec(ctx, "GRANT CONNECT ON DATABASE helivanta_development TO "+pgx.Identifier{role.name}.Sanitize()); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `ALTER DATABASE helivanta_development ALLOW_CONNECTIONS true`)
		return err
	}); err != nil {
		return errors.New("awsdevdb: database access initialization unavailable; inspect retained database before recovery")
	}
	cfg := admin.Config().Copy()
	cfg.Database, cfg.User, cfg.Password = Database, "helivanta", passwords.owner
	owner, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return errors.New("awsdevdb: fresh owner authentication unavailable")
	}
	defer func() {
		if closeConnection(ctx, owner) != nil {
			err = errors.New("awsdevdb: owner connection cleanup unavailable")
		}
	}()
	if err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `ALTER SCHEMA public OWNER TO helivanta; REVOKE ALL ON SCHEMA public FROM PUBLIC;
		 ALTER DEFAULT PRIVILEGES FOR ROLE helivanta IN SCHEMA public GRANT SELECT,INSERT,UPDATE,DELETE ON TABLES TO hms_app;
		 ALTER DEFAULT PRIVILEGES FOR ROLE helivanta IN SCHEMA public GRANT USAGE,SELECT ON SEQUENCES TO hms_app`); err != nil {
			return err
		}
		for _, role := range roles {
			if _, err := tx.Exec(ctx, "GRANT USAGE ON SCHEMA public TO "+pgx.Identifier{role.name}.Sanitize()); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return errors.New("awsdevdb: schema access initialization unavailable; inspect retained database before recovery")
	}
	return nil
}

func passwordVerifier(user, password string) (string, error) {
	client, err := scram.SHA256.NewClient(user, password, "")
	if err != nil {
		return "", errors.New("awsdevdb: credential derivation unavailable")
	}
	salt := make([]byte, 18)
	if _, err := rand.Read(salt); err != nil {
		return "", errors.New("awsdevdb: credential entropy unavailable")
	}
	stored, err := client.GetStoredCredentialsWithError(scram.KeyFactors{Salt: string(salt), Iters: 32768})
	if err != nil {
		return "", errors.New("awsdevdb: credential derivation unavailable")
	}
	encode := base64.StdEncoding.EncodeToString
	return "SCRAM-SHA-256$32768:" + encode(salt) + "$" + encode(stored.StoredKey) + ":" + encode(stored.ServerKey), nil
}

func closeConnection(ctx context.Context, conn *pgx.Conn) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return conn.Close(cleanup)
}
