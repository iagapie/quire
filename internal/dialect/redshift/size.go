package redshift

import (
	"context"
	"database/sql"

	"github.com/iagapie/quire/internal/dialect"
)

// TableSize reads SVV_TABLE_INFO, whose size is in 1 MB blocks. Redshift has no
// indexes, so IndexBytes is 0 and Indexes is empty; DataBytes equals TotalBytes.
// Empty tables are missing from the view and count as 0.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, _, schema, table string) (dialect.TableSize, error) {
	var rows, size sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT tbl_rows::bigint, size::bigint FROM svv_table_info WHERE "schema" = $1 AND "table" = $2`,
		schema, table).Scan(&rows, &size)
	if err != nil && err != sql.ErrNoRows {
		return dialect.TableSize{}, err
	}
	out := dialect.TableSize{Rows: 0, Indexes: []dialect.IndexSize{}}
	if rows.Valid {
		out.Rows = rows.Int64
	}
	if size.Valid {
		out.DataBytes = size.Int64 * 1048576
	}
	out.TotalBytes = out.DataBytes
	return out, nil
}
