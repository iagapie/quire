package sqlite

import (
	"context"
	"database/sql"

	"github.com/iagapie/quire/internal/dialect"
)

// TableSize sums the pages of the table and of each index from the dbstat virtual
// table. Rows is COUNT(*), like TableStats. Free pages belong to no table and are
// not counted. An index without its own b-tree (the primary key of a WITHOUT ROWID
// table is the table itself) has Bytes -1.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, database, _, table string) (dialect.TableSize, error) {
	schema := schemaArg(database)
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1, Indexes: []dialect.IndexSize{}}
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+d.Qualify(database, "", table)).Scan(&out.Rows); err != nil {
		return out, err
	}
	var data sql.NullInt64
	if err := q.QueryRowContext(ctx, "SELECT SUM(pgsize) FROM dbstat(?) WHERE name = ?", schema, table).Scan(&data); err != nil {
		return out, err
	}
	rows, err := q.QueryContext(ctx, `SELECT il.name, (SELECT SUM(pgsize) FROM dbstat(?) WHERE name = il.name)
FROM pragma_index_list(?, ?) il ORDER BY il.name`, schema, table, schema)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	var idx int64
	for rows.Next() {
		var s dialect.IndexSize
		var b sql.NullInt64
		if err := rows.Scan(&s.Name, &b); err != nil {
			return out, err
		}
		s.Bytes = -1
		if b.Valid {
			s.Bytes = b.Int64
			idx += b.Int64
		}
		out.Indexes = append(out.Indexes, s)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if data.Valid {
		out.DataBytes, out.IndexBytes, out.TotalBytes = data.Int64, idx, data.Int64+idx
	}
	return out, nil
}
