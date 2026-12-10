package clickhouse

import (
	"context"
	"database/sql"
	"sort"

	"github.com/iagapie/quire/internal/dialect"
)

// TableSize reads system.tables (rows and bytes of the active parts, -1 for engines
// without them) and, for MergeTree tables, the primary key size from system.parts and
// the data skipping index sizes from system.data_skipping_indices. TotalBytes is the
// bytes on disk of the active parts; IndexBytes is the primary key plus the skipping
// indices, and DataBytes is the rest (column data and marks). The primary key size is
// primary_key_bytes_in_memory (the sparse index is loaded into memory; its file is
// about as large), so it is approximate. Skipping index sizes are -1 on servers
// without data_compressed_bytes in system.data_skipping_indices.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, database, _, table string) (dialect.TableSize, error) {
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1, Indexes: []dialect.IndexSize{}}
	var rows, total sql.NullInt64
	var key string
	if err := q.QueryRowContext(ctx, `SELECT toInt64OrNull(total_rows), toInt64OrNull(total_bytes), primary_key
FROM system.tables WHERE database = ? AND name = ?`, database, table).Scan(&rows, &total, &key); err != nil {
		return out, err
	}
	if rows.Valid {
		out.Rows = rows.Int64
	}
	if total.Valid {
		out.TotalBytes = total.Int64
	}

	var idx int64
	known := total.Valid
	if key != "" {
		var parts, pk int64
		if err := q.QueryRowContext(ctx, `SELECT toInt64(count()), toInt64(sum(primary_key_bytes_in_memory)) FROM system.parts
WHERE database = ? AND table = ? AND active`, database, table).Scan(&parts, &pk); err != nil {
			return out, err
		}
		s := dialect.IndexSize{Name: "PRIMARY KEY", Bytes: -1}
		if parts > 0 {
			s.Bytes = pk
			idx += pk
		}
		out.Indexes = append(out.Indexes, s)
	}

	sizes, err := q.QueryContext(ctx, `SELECT name, toInt64(data_compressed_bytes) FROM system.data_skipping_indices WHERE database = ? AND table = ?`, database, table)
	if err != nil { // an older server without the size columns: names only
		sizes, err = q.QueryContext(ctx, `SELECT name, toInt64(-1) FROM system.data_skipping_indices WHERE database = ? AND table = ?`, database, table)
		if err != nil {
			return out, err
		}
	}
	defer func() { _ = sizes.Close() }()
	for sizes.Next() {
		var s dialect.IndexSize
		if err := sizes.Scan(&s.Name, &s.Bytes); err != nil {
			return out, err
		}
		if s.Bytes > 0 {
			idx += s.Bytes
		}
		out.Indexes = append(out.Indexes, s)
	}
	if err := sizes.Err(); err != nil {
		return out, err
	}
	sort.Slice(out.Indexes, func(i, j int) bool { return out.Indexes[i].Name < out.Indexes[j].Name })
	if known {
		idx = min(idx, out.TotalBytes)
		out.IndexBytes, out.DataBytes = idx, out.TotalBytes-idx
	}
	return out, nil
}
