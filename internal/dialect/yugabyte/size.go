package yugabyte

import (
	"context"
	"database/sql"

	"github.com/iagapie/quire/internal/dialect"
	"github.com/iagapie/quire/internal/dialect/postgres"
)

// TableSize overrides PostgreSQL's: YugabyteDB keeps tables and indexes in DocDB, not
// in heap files, so pg_relation_size and friends report 0 and would be misleading.
// Only the planner row estimate and the index names are available; every byte count
// is -1.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, _, schema, table string) (dialect.TableSize, error) {
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1}
	var rows sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT c.reltuples::bigint FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2`, schema, table).Scan(&rows)
	if err != nil {
		return out, err
	}
	if rows.Valid && rows.Int64 >= 0 {
		out.Rows = rows.Int64
	}
	out.Indexes, err = postgres.IndexNames(ctx, q, schema, table)
	return out, err
}
