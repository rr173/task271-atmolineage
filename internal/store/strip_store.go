package store

import (
	"database/sql"
	"errors"

	"task271-atmolineage/internal/model"
)

// StripStore 提供影像条带的持久化操作。
type StripStore struct {
	db *DB
}

// NewStripStore 构造条带仓库。
func NewStripStore(db *DB) *StripStore {
	return &StripStore{db: db}
}

const stripCols = `id, batch_id, strip_code, sensor, orbit_no,
	min_lon, max_lon, min_lat, max_lat, acquired_at, crs, cloud_cover_pct, status, created_at`

// CreateStrip 插入条带；批次内条带编码冲突返回 ErrDuplicate。
func (s *StripStore) CreateStrip(st *model.ImageStrip) error {
	_, err := s.db.sql.Exec(`
		INSERT INTO image_strips (id, batch_id, strip_code, sensor, orbit_no,
			min_lon, max_lon, min_lat, max_lat, acquired_at, crs, cloud_cover_pct, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		st.ID, st.BatchID, st.StripCode, st.Sensor, st.OrbitNo,
		st.BBox.MinLon, st.BBox.MaxLon, st.BBox.MinLat, st.BBox.MaxLat,
		st.AcquiredAt, st.CRS, st.CloudCoverPct, st.Status, st.CreatedAt)
	if isUniqueViolation(err) {
		return model.ErrDuplicate
	}
	return err
}

// GetStrip 按 ID 查询条带。
func (s *StripStore) GetStrip(id string) (*model.ImageStrip, error) {
	row := s.db.sql.QueryRow(`SELECT `+stripCols+` FROM image_strips WHERE id = ?`, id)
	return scanStrip(row)
}

// GetStripByCode 按批次+条带编码查询。
func (s *StripStore) GetStripByCode(batchID, code string) (*model.ImageStrip, error) {
	row := s.db.sql.QueryRow(`SELECT `+stripCols+` FROM image_strips WHERE batch_id = ? AND strip_code = ?`, batchID, code)
	return scanStrip(row)
}

// ListStripsByBatch 列出批次下全部条带。
func (s *StripStore) ListStripsByBatch(batchID string) ([]*model.ImageStrip, error) {
	rows, err := s.db.sql.Query(`SELECT `+stripCols+` FROM image_strips WHERE batch_id = ? ORDER BY acquired_at`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.ImageStrip
	for rows.Next() {
		st, err := scanStrip(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// CountStripsByBatch 统计批次下条带数。
func (s *StripStore) CountStripsByBatch(batchID string) (int, error) {
	var n int
	err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM image_strips WHERE batch_id = ?`, batchID).Scan(&n)
	return n, err
}

// UpdateStripStatus 更新条带状态。
func (s *StripStore) UpdateStripStatus(id, status string) error {
	res, err := s.db.sql.Exec(`UPDATE image_strips SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return err
	}
	return requireRows(res)
}

func scanStrip(row scanner) (*model.ImageStrip, error) {
	var st model.ImageStrip
	err := row.Scan(&st.ID, &st.BatchID, &st.StripCode, &st.Sensor, &st.OrbitNo,
		&st.BBox.MinLon, &st.BBox.MaxLon, &st.BBox.MinLat, &st.BBox.MaxLat,
		&st.AcquiredAt, &st.CRS, &st.CloudCoverPct, &st.Status, &st.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}
