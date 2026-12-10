package mssql

import (
	"context"
	"errors"

	"github.com/iagapie/quire/internal/dialect"
)

// TableSize reads sys.dm_db_partition_stats (needs VIEW DATABASE STATE). Pages are
// 8 KB and used_page_count includes the LOB and row-overflow pages. A heap or the
// clustered index IS the table's data: DataBytes is that (index_id 0 or 1) and the
// clustered index is still listed in Indexes with the same size, so it overlaps
// DataBytes; IndexBytes covers the nonclustered indexes only. A heap has no name and
// is not listed.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, _, schema, table string) (dialect.TableSize, error) {
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1, Indexes: []dialect.IndexSize{}}
	rows, err := q.QueryContext(ctx, `
SELECT i.index_id, COALESCE(i.name, ''), COALESCE(SUM(ps.used_page_count), 0) * 8192,
       COALESCE(SUM(CASE WHEN i.index_id IN (0, 1) THEN ps.row_count END), 0)
FROM sys.indexes i
LEFT JOIN sys.dm_db_partition_stats ps ON ps.object_id = i.object_id AND ps.index_id = i.index_id
WHERE i.object_id = OBJECT_ID(@p1) AND i.is_hypothetical = 0
GROUP BY i.index_id, i.name
ORDER BY i.name`, d.Qualify("", schema, table))
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	var data, idx int64
	found := false
	for rows.Next() {
		var id int
		var name string
		var bytes, n int64
		if err := rows.Scan(&id, &name, &bytes, &n); err != nil {
			return out, err
		}
		found = true
		if id <= 1 {
			data += bytes
			out.Rows = n
		} else {
			idx += bytes
		}
		if id > 0 {
			out.Indexes = append(out.Indexes, dialect.IndexSize{Name: name, Bytes: bytes})
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if !found {
		return out, errors.New("table not found")
	}
	out.DataBytes, out.IndexBytes, out.TotalBytes = data, idx, data+idx
	return out, nil
}
