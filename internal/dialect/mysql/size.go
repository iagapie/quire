package mysql

import (
	"context"
	"database/sql"

	"github.com/iagapie/quire/internal/dialect"
)

// TableSize reads information_schema.TABLES. For InnoDB the clustered (PRIMARY)
// index is the table itself: DataBytes (DATA_LENGTH) already contains it, and
// IndexBytes (INDEX_LENGTH) covers the secondary indexes only. The PRIMARY entry in
// Indexes therefore overlaps DataBytes. Rows is an estimate.
//
// Per-index sizes come from mysql.innodb_index_stats (pages x page size, MySQL and
// MariaDB); without access to the mysql schema (or without InnoDB statistics) the
// indexes are listed from STATISTICS with Bytes -1. TiDB inherits this and ends up
// on that fallback.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, database, _, table string) (dialect.TableSize, error) {
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1}
	var rows, data, idx sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT TABLE_ROWS, DATA_LENGTH, INDEX_LENGTH FROM information_schema.TABLES
WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?`, database, table).Scan(&rows, &data, &idx)
	if err != nil {
		return out, err
	}
	if rows.Valid {
		out.Rows = rows.Int64
	}
	if data.Valid && idx.Valid {
		out.DataBytes, out.IndexBytes = data.Int64, idx.Int64
		out.TotalBytes = data.Int64 + idx.Int64
	}

	names, err := q.QueryContext(ctx, `SELECT DISTINCT INDEX_NAME FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY INDEX_NAME`, database, table)
	if err != nil {
		return out, err
	}
	defer func() { _ = names.Close() }()
	out.Indexes = []dialect.IndexSize{}
	pos := map[string]int{}
	for names.Next() {
		var s dialect.IndexSize
		if err := names.Scan(&s.Name); err != nil {
			return out, err
		}
		s.Bytes = -1
		pos[s.Name] = len(out.Indexes)
		out.Indexes = append(out.Indexes, s)
	}
	if err := names.Err(); err != nil {
		return out, err
	}

	stats, err := q.QueryContext(ctx, `SELECT index_name, stat_value * @@innodb_page_size FROM mysql.innodb_index_stats
WHERE database_name = ? AND table_name = ? AND stat_name = 'size'`, database, table)
	if err != nil {
		return out, nil // no privileges on the mysql schema, or not InnoDB statistics
	}
	defer func() { _ = stats.Close() }()
	var scanErr error
	for scanErr == nil && stats.Next() {
		var name string
		var b int64
		if scanErr = stats.Scan(&name, &b); scanErr == nil {
			if i, ok := pos[name]; ok {
				out.Indexes[i].Bytes = b
			}
		}
	}
	if scanErr != nil || stats.Err() != nil {
		for i := range out.Indexes {
			out.Indexes[i].Bytes = -1 // sizes are all or nothing
		}
	}
	return out, nil
}
