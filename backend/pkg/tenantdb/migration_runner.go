package tenantdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math/big"
	"slices"
	"strings"
	"time"
)

var ErrInvalidMigration = errors.New("tenantdb: invalid migration")

// Migrate applies ordered migrations once on a dedicated, session-affine admin connection.
func (d *DB) Migrate(ctx context.Context, migs []Migration) (err error) {
	return d.migrate(ctx, migs, nil)
}

type migrationCheckpoint struct {
	ids       []string
	relations int
}

// MigrateFromCheckpoint verifies the retained ledger under the migration lock before applying remaining steps.
func (d *DB) MigrateFromCheckpoint(ctx context.Context, remaining []Migration, appliedIDs []string, relations int) error {
	ids := slices.Clone(appliedIDs)
	slices.Sort(ids)
	if len(ids) == 0 || relations < 1 {
		return ErrInvalidMigration
	}
	for i, id := range ids {
		if strings.TrimSpace(id) == "" || (i > 0 && id == ids[i-1]) {
			return ErrInvalidMigration
		}
	}
	for _, m := range remaining {
		if _, exists := slices.BinarySearch(ids, m.ID); exists {
			return ErrInvalidMigration
		}
	}
	return d.migrate(ctx, remaining, &migrationCheckpoint{ids: ids, relations: relations})
}

func (d *DB) migrate(ctx context.Context, migs []Migration, checkpoint *migrationCheckpoint) (err error) {
	if d.admin == nil {
		return errNoSchemaPool
	}
	for _, m := range migs {
		if strings.TrimSpace(m.ID) == "" || (strings.TrimSpace(m.SQL) == "") == (len(m.ConcurrentIndexes) == 0) {
			return ErrInvalidMigration
		}
		for _, index := range m.ConcurrentIndexes {
			if e := validateConcurrentIndex(index); e != nil {
				return e
			}
		}
	}
	pool, err := d.admin.DB()
	if err != nil {
		return err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if e := conn.Close(); e != nil && !errors.Is(e, sql.ErrConnDone) {
			err = errors.Join(err, e)
		}
	}()
	var lockTimeout, statementTimeout string
	if err = conn.QueryRowContext(ctx, `SELECT current_setting('lock_timeout'),current_setting('statement_timeout')`).Scan(&lockTimeout, &statementTimeout); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, e := conn.ExecContext(cleanup, `SELECT set_config('lock_timeout',$1,false),set_config('statement_timeout',$2,false),pg_advisory_unlock(hashtextextended('helivanta.schema_migrations',0))`, lockTimeout, statementTimeout)
		if e != nil {
			// A failed cleanup must not return a session holding a lock/settings to the pool.
			discard := conn.Raw(func(any) error { return driver.ErrBadConn })
			if discard != nil && !errors.Is(discard, driver.ErrBadConn) && !errors.Is(discard, sql.ErrConnDone) {
				e = errors.Join(e, discard)
			}
			err = errors.Join(err, fmt.Errorf("release migration session: %w", e))
		}
	}()
	if _, err = conn.ExecContext(ctx, `SELECT set_config('lock_timeout','5s',false),set_config('statement_timeout','10min',false)`); err != nil {
		return err
	}
	if err = acquireMigrationLock(ctx, conn); err != nil {
		return err
	}
	if checkpoint != nil {
		if err = verifyMigrationCheckpoint(ctx, conn, checkpoint); err != nil {
			return err
		}
	}
	if _, err = conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (id text PRIMARY KEY,applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	for _, m := range migs {
		if len(m.ConcurrentIndexes) > 0 {
			err = migrateConcurrentIndexes(ctx, conn, m)
		} else {
			err = migrateTransactional(ctx, conn, m)
		}
		if err != nil {
			return fmt.Errorf("migration %s: %w", m.ID, err)
		}
	}
	return nil
}

func verifyMigrationCheckpoint(ctx context.Context, conn *sql.Conn, expected *migrationCheckpoint) (err error) {
	unavailable := errors.New("tenantdb: retained migration checkpoint changed or unavailable")
	rows, err := conn.QueryContext(ctx, `SELECT id FROM public.schema_migrations ORDER BY id COLLATE "C" LIMIT $1`, len(expected.ids)+1)
	if err != nil {
		return unavailable
	}
	defer func() {
		if rows.Close() != nil {
			err = unavailable
		}
	}()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			break
		}
		ids = append(ids, id)
	}
	err = errors.Join(err, rows.Err())
	if err != nil || !slices.Equal(ids, expected.ids) {
		return unavailable
	}
	var relations, invalidIndexes int
	err = conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
	 WHERE n.nspname NOT IN('pg_catalog','information_schema') AND n.nspname !~ '^pg_' AND c.relkind IN('r','p','f','v','m')`).Scan(&relations)
	if err != nil || relations != expected.relations {
		return unavailable
	}
	err = conn.QueryRowContext(ctx, `SELECT count(*) FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid JOIN pg_namespace n ON n.oid=c.relnamespace
	 WHERE NOT i.indisvalid AND n.nspname NOT IN('pg_catalog','information_schema') AND n.nspname !~ '^pg_'`).Scan(&invalidIndexes)
	if err != nil || invalidIndexes != 0 {
		return unavailable
	}
	return nil
}

func migrateTransactional(ctx context.Context, conn *sql.Conn, m Migration) (err error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if e := tx.Rollback(); e != nil && !errors.Is(e, sql.ErrTxDone) {
			err = errors.Join(err, e)
		}
	}()
	result, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(id) VALUES($1) ON CONFLICT DO NOTHING`, m.ID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count > 0 {
		if _, err = tx.ExecContext(ctx, m.SQL); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func migrateConcurrentIndexes(ctx context.Context, conn *sql.Conn, m Migration) error {
	var applied bool
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE id=$1)`, m.ID).Scan(&applied); err != nil {
		return err
	}
	if applied {
		return nil
	}
	for _, index := range m.ConcurrentIndexes {

		exists, usable, err := inspectConcurrentIndex(ctx, conn, index)
		if err != nil {
			return err
		}

		if exists && usable {
			continue
		}
		command := concurrentIndexSQL(index)
		if exists {
			command = "REINDEX INDEX CONCURRENTLY " + pgx.Identifier{"public", index.Name}.Sanitize()
		}
		if _, err := conn.ExecContext(ctx, command); err != nil {
			return err
		}
		_, usable, err = inspectConcurrentIndex(ctx, conn, index)
		if err != nil {
			return err
		}
		if !usable {
			return fmt.Errorf("%w: %s", ErrMigrationIndexConflict, index.Name)
		}
	}
	_, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations(id) VALUES($1)`, m.ID)
	return err
}

func acquireMigrationLock(ctx context.Context, conn *sql.Conn) error {
	wait, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	backoff := 10 * time.Millisecond
	for {
		var locked bool
		// A blocking lock waiter retains a snapshot that concurrent index validation needs.
		if err := conn.QueryRowContext(wait, `SELECT pg_try_advisory_lock(hashtextextended('helivanta.schema_migrations',0))`).Scan(&locked); err != nil {
			return err
		}
		if locked {
			return nil
		}
		jitter, err := rand.Int(rand.Reader, big.NewInt(int64(backoff)))
		if err != nil {
			return fmt.Errorf("migration lock jitter: %w", err)
		}
		timer := time.NewTimer(backoff + time.Duration(jitter.Int64()))
		select {
		case <-timer.C:
		case <-wait.Done():
			timer.Stop()
			return wait.Err()
		}
		backoff = min(backoff*2, 100*time.Millisecond)
	}
}
