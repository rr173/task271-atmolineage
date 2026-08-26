package store

// Stats 汇总各表行数，供 /api/selfcheck 与 --smoke-test 使用。
type Stats struct {
	Batches            int
	Strips             int
	Parameters         int
	Edges              int
	BrokenEdges        int
	ConfirmedEdges     int
	Snapshots          int
	PublishedSnapshots int
}

// Counts 返回全库计数统计。
func (d *DB) Counts() (Stats, error) {
	var st Stats
	queries := []struct {
		dst *int
		sql string
	}{
		{&st.Batches, `SELECT COUNT(*) FROM product_batches`},
		{&st.Strips, `SELECT COUNT(*) FROM image_strips`},
		{&st.Parameters, `SELECT COUNT(*) FROM atmos_parameters`},
		{&st.Edges, `SELECT COUNT(*) FROM lineage_edges`},
		{&st.BrokenEdges, `SELECT COUNT(*) FROM lineage_edges WHERE status = 'broken'`},
		{&st.ConfirmedEdges, `SELECT COUNT(*) FROM lineage_edges WHERE status = 'confirmed'`},
		{&st.Snapshots, `SELECT COUNT(*) FROM lineage_snapshots`},
		{&st.PublishedSnapshots, `SELECT COUNT(*) FROM lineage_snapshots WHERE status = 'published'`},
	}
	for _, q := range queries {
		if err := d.sql.QueryRow(q.sql).Scan(q.dst); err != nil {
			return st, err
		}
	}
	return st, nil
}
