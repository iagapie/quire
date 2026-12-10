package oracle

import (
	"context"
	"database/sql"
	"strings"

	"github.com/iagapie/quire/internal/dialect"
)

// TableSize reads segment sizes from DBA_SEGMENTS, or from USER_SEGMENTS when the
// user cannot read the DBA views and the schema is the user's own; for another schema
// without access the byte counts are -1 and only the index names are returned.
// DataBytes is the table segment(s) (all partitions) plus its LOB segments and LOB
// indexes; IndexBytes sums the other indexes. Segments of an empty table may not
// exist yet (deferred creation), which counts as 0. Rows is NUM_ROWS (-1 until stats
// are gathered). For an index-organized table the data lives in the primary key
// index segment, so DataBytes is 0 and that index carries the size.
func (d *Driver) TableSize(ctx context.Context, q dialect.Querier, _, schema, table string) (dialect.TableSize, error) {
	out := dialect.TableSize{Rows: -1, TotalBytes: -1, DataBytes: -1, IndexBytes: -1, Indexes: []dialect.IndexSize{}}
	owner, tbl := sql.Named("owner", schema), sql.Named("tbl", table)
	var rows sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT num_rows FROM all_tables WHERE owner = :owner AND table_name = :tbl`, owner, tbl).Scan(&rows); err != nil {
		return out, err
	}
	if rows.Valid {
		out.Rows = rows.Int64
	}

	seg := `SELECT segment_name, SUM(bytes) b FROM dba_segments WHERE owner = :owner GROUP BY segment_name`
	var probe int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM dba_segments WHERE owner = :owner AND ROWNUM = 1`, owner).Scan(&probe); err != nil {
		var user string
		if err := q.QueryRowContext(ctx, `SELECT USER FROM dual`).Scan(&user); err == nil && strings.EqualFold(user, schema) {
			seg = `SELECT segment_name, SUM(bytes) b FROM user_segments GROUP BY segment_name`
		} else {
			seg = ""
		}
	}

	ix, err := q.QueryContext(ctx, `WITH seg AS (`+orEmpty(seg)+`)
SELECT i.index_name, `+pick(seg != "", `NVL((SELECT b FROM seg WHERE segment_name = i.index_name), 0)`, `-1`)+`
FROM all_indexes i WHERE i.table_owner = :owner AND i.table_name = :tbl AND i.index_type <> 'LOB'
ORDER BY i.index_name`, owner, tbl)
	if err != nil {
		return out, err
	}
	defer func() { _ = ix.Close() }()
	var idx int64
	for ix.Next() {
		var s dialect.IndexSize
		if err := ix.Scan(&s.Name, &s.Bytes); err != nil {
			return out, err
		}
		if s.Bytes > 0 {
			idx += s.Bytes
		}
		out.Indexes = append(out.Indexes, s)
	}
	if err := ix.Err(); err != nil || seg == "" {
		return out, err
	}

	var data int64
	if err := q.QueryRowContext(ctx, `WITH seg AS (`+seg+`)
SELECT NVL(SUM(b), 0) FROM seg WHERE segment_name = :tbl OR segment_name IN
  (SELECT segment_name FROM all_lobs WHERE owner = :owner AND table_name = :tbl
   UNION SELECT index_name FROM all_lobs WHERE owner = :owner AND table_name = :tbl)`, owner, tbl).Scan(&data); err != nil {
		return out, err
	}
	out.DataBytes, out.IndexBytes, out.TotalBytes = data, idx, data+idx
	return out, nil
}

func orEmpty(seg string) string {
	if seg == "" {
		return `SELECT CAST(NULL AS VARCHAR2(128)) segment_name, CAST(NULL AS NUMBER) b FROM dual WHERE 1 = 0`
	}
	return seg
}

func pick(ok bool, a, b string) string {
	if ok {
		return a
	}
	return b
}
