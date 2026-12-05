package tenantdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

var ErrMigrationIndexConflict = errors.New("tenantdb: index definition conflicts with migration")
var migrationIdentifier = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

func validateConcurrentIndex(index ConcurrentIndex) error {
	if !migrationIdentifier.MatchString(index.Name) || !migrationIdentifier.MatchString(index.Table) || len(index.Columns) == 0 || len(index.Columns) > 32 {
		return ErrInvalidMigration
	}
	method := concurrentIndexMethod(index)
	if method != "btree" && method != "gin" {
		return ErrInvalidMigration
	}
	seen := map[string]bool{}
	for _, column := range index.Columns {
		if !migrationIdentifier.MatchString(column.Name) || seen[column.Name] {
			return ErrInvalidMigration
		}
		if method == "btree" && column.OperatorClass != "" || method == "gin" && (column.OperatorClass != "gin_trgm_ops" || column.Descending) {
			return ErrInvalidMigration
		}
		seen[column.Name] = true
	}
	return nil
}

func concurrentIndexMethod(index ConcurrentIndex) string {
	if index.Method == "" {
		return "btree"
	}
	return index.Method
}

func concurrentIndexSQL(index ConcurrentIndex) string {
	keys := make([]string, 0, len(index.Columns))
	for _, column := range index.Columns {
		key := pgx.Identifier{column.Name}.Sanitize()
		if column.OperatorClass != "" {
			key += " " + pgx.Identifier{"public", column.OperatorClass}.Sanitize()
		}
		if column.Descending {
			key += " DESC"
		}
		keys = append(keys, key)
	}
	return "CREATE INDEX CONCURRENTLY " + pgx.Identifier{index.Name}.Sanitize() + " ON " + pgx.Identifier{"public", index.Table}.Sanitize() + " USING " + concurrentIndexMethod(index) + " (" + strings.Join(keys, ",") + ")"
}

func inspectConcurrentIndex(ctx context.Context, conn *sql.Conn, index ConcurrentIndex) (exists bool, usable bool, err error) {
	var kind, method string
	var valid, ready, live, unique, primary, exclusion, plain, tableMatch bool
	var keys, total int
	err = conn.QueryRowContext(ctx, `SELECT c.relkind::text,am.amname,i.indisvalid,i.indisready,i.indislive,i.indisunique,i.indisprimary,i.indisexclusion,i.indpred IS NULL AND i.indexprs IS NULL,i.indrelid=to_regclass($2),i.indnkeyatts,i.indnatts FROM pg_class c JOIN pg_index i ON i.indexrelid=c.oid JOIN pg_am am ON am.oid=c.relam WHERE c.oid=to_regclass($1)`, "public."+index.Name, "public."+index.Table).Scan(&kind, &method, &valid, &ready, &live, &unique, &primary, &exclusion, &plain, &tableMatch, &keys, &total)
	if errors.Is(err, sql.ErrNoRows) {
		var collision bool
		if e := conn.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, "public."+index.Name).Scan(&collision); e != nil {
			return false, false, e
		}
		if collision {
			return true, false, fmt.Errorf("%w: %s", ErrMigrationIndexConflict, index.Name)
		}
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if kind != "i" || method != concurrentIndexMethod(index) || !live || (valid && !ready) || unique || primary || exclusion || !plain || !tableMatch || keys != len(index.Columns) || total != len(index.Columns) {
		return true, false, fmt.Errorf("%w: %s", ErrMigrationIndexConflict, index.Name)
	}
	rows, err := conn.QueryContext(ctx, `SELECT a.attname,(i.indoption[(k.position-1)::int]&1)=1,(i.indoption[(k.position-1)::int]&2)=2,i.indcollation[(k.position-1)::int]=a.attcollation,o.opcdefault,o.opcname,n.nspname,EXISTS(SELECT 1 FROM pg_depend d JOIN pg_extension e ON e.oid=d.refobjid WHERE d.classid='pg_opclass'::regclass AND d.objid=o.oid AND d.refclassid='pg_extension'::regclass AND d.deptype='e' AND e.extname='pg_trgm' AND e.extnamespace='public'::regnamespace) FROM pg_index i CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY k(attnum,position) JOIN pg_attribute a ON a.attrelid=i.indrelid AND a.attnum=k.attnum JOIN pg_opclass o ON o.oid=i.indclass[(k.position-1)::int] JOIN pg_namespace n ON n.oid=o.opcnamespace WHERE i.indexrelid=to_regclass($1) ORDER BY k.position`, "public."+index.Name)
	if err != nil {
		return true, false, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	count := 0
	for rows.Next() {
		var name, operatorClass, operatorSchema string
		var descending, nullsFirst, defaultCollation, defaultOperator, trigramOperator bool
		if err := rows.Scan(&name, &descending, &nullsFirst, &defaultCollation, &defaultOperator, &operatorClass, &operatorSchema, &trigramOperator); err != nil {
			return true, false, err
		}
		if count >= len(index.Columns) || name != index.Columns[count].Name || descending != index.Columns[count].Descending || nullsFirst != descending || !defaultCollation {
			return true, false, fmt.Errorf("%w: %s", ErrMigrationIndexConflict, index.Name)
		}
		if method == "btree" && !defaultOperator || method == "gin" && (operatorClass != index.Columns[count].OperatorClass || operatorSchema != "public" || !trigramOperator) {
			return true, false, fmt.Errorf("%w: %s", ErrMigrationIndexConflict, index.Name)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return true, false, err
	}
	if count != len(index.Columns) {
		return true, false, fmt.Errorf("%w: %s", ErrMigrationIndexConflict, index.Name)
	}
	return true, valid && ready, nil
}
