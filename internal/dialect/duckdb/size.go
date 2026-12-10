package duckdb

import (
	"context"
	"sort"

	"github.com/iagapie/quire/internal/dialect"
)

// TableSize reports the row estimate from duckdb_tables() and the index names (the
// same as Indexes lists). DuckDB exposes no per-table or per-index byte sizes (only
// whole-database ones via pragma_database_size), so every byte count is -1.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, database, schema, table string) (dialect.TableSize, error) {
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1, Indexes: []dialect.IndexSize{}}
	if err := q.QueryRowContext(ctx, `SELECT estimated_size FROM duckdb_tables() WHERE database_name = $1 AND schema_name = $2 AND table_name = $3`,
		database, schema, table).Scan(&out.Rows); err != nil {
		return out, err
	}
	ixs, err := d.Indexes(ctx, q, database, schema, table)
	if err != nil {
		return out, err
	}
	for _, ix := range ixs {
		out.Indexes = append(out.Indexes, dialect.IndexSize{Name: ix.Name, Bytes: -1})
	}
	sort.Slice(out.Indexes, func(i, j int) bool { return out.Indexes[i].Name < out.Indexes[j].Name })
	return out, nil
}
