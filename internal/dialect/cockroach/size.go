package cockroach

import (
	"context"
	"database/sql"

	"github.com/iagapie/quire/internal/dialect"
	"github.com/iagapie/quire/internal/dialect/postgres"
)

// TableSize overrides PostgreSQL's: CockroachDB stores data in ranges, so
// pg_relation_size and pg_table_size are not meaningful. Sizes would need
// SHOW RANGES ... WITH DETAILS (expensive, and not per index for the table), so only
// the row estimate and the index names are returned; every byte count is -1.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, database, schema, table string) (dialect.TableSize, error) {
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1}
	var rows sql.NullInt64
	// database.schema: a bare name would be read as a database first.
	from := dialect.Join(d.Quote, database, schema)
	err := q.QueryRowContext(ctx, `SELECT estimated_row_count FROM [SHOW TABLES FROM `+from+`] WHERE table_name = $1`, table).Scan(&rows)
	if err != nil {
		return out, err
	}
	if rows.Valid {
		out.Rows = rows.Int64
	}
	out.Indexes, err = postgres.IndexNames(ctx, q, schema, table)
	return out, err
}
