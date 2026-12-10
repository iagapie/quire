package postgres

import (
	"context"
	"database/sql"

	"github.com/iagapie/quire/internal/dialect"
)

// TableSize reads the size of a table from the catalog. DataBytes is pg_table_size
// (heap + TOAST + free space/visibility maps), IndexBytes is pg_indexes_size and
// TotalBytes is pg_total_relation_size. Rows is the planner estimate (-1 before the
// first VACUUM/ANALYZE).
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, _, schema, table string) (dialect.TableSize, error) {
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1}
	var rows, total, data, idx sql.NullInt64
	err := q.QueryRowContext(ctx, `
SELECT c.reltuples::bigint, pg_total_relation_size(c.oid), pg_table_size(c.oid), pg_indexes_size(c.oid)
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1 AND c.relname = $2`, schema, table).Scan(&rows, &total, &data, &idx)
	if err != nil {
		return out, err
	}
	if rows.Valid && rows.Int64 >= 0 {
		out.Rows = rows.Int64
	}
	if total.Valid {
		out.TotalBytes, out.DataBytes, out.IndexBytes = total.Int64, data.Int64, idx.Int64
	}
	out.Indexes, err = indexSizes(ctx, q, schema, table, true)
	return out, err
}

// IndexNames lists the index names of a table with unknown sizes, for engines
// built on PostgreSQL that cannot report relation sizes.
func IndexNames(ctx context.Context, q dialect.Querier, schema, table string) ([]dialect.IndexSize, error) {
	return indexSizes(ctx, q, schema, table, false)
}

func indexSizes(ctx context.Context, q dialect.Querier, schema, table string, sized bool) ([]dialect.IndexSize, error) {
	rows, err := q.QueryContext(ctx, `
SELECT ic.relname, CASE WHEN $3 THEN pg_relation_size(i.indexrelid) ELSE -1 END
FROM pg_index i
JOIN pg_class tc ON tc.oid = i.indrelid
JOIN pg_namespace n ON n.oid = tc.relnamespace
JOIN pg_class ic ON ic.oid = i.indexrelid
WHERE n.nspname = $1 AND tc.relname = $2
ORDER BY ic.relname`, schema, table, sized)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []dialect.IndexSize{}
	for rows.Next() {
		var s dialect.IndexSize
		if err := rows.Scan(&s.Name, &s.Bytes); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
