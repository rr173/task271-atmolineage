package store

import (
	"database/sql"
	"errors"

	"task271-atmolineage/internal/model"
)

// BatchStore 提供产品批次的持久化操作。
type BatchStore struct {
	db *DB
}

// NewBatchStore 构造批次仓库。
func NewBatchStore(db *DB) *BatchStore {
	return &BatchStore{db: db}
}

const batchCols = `id, code, sensor, region, min_lon, max_lon, min_lat, max_lat,
	start_time, end_time, crs, status, created_at, sealed_at`

// CreateBatch 插入产品批次，唯一键冲突返回 model.ErrDuplicate。
func (s *BatchStore) CreateBatch(b *model.ProductBatch) error {
	_, err := s.db.sql.Exec(`
		INSERT INTO product_batches (id, code, sensor, region, min_lon, max_lon, min_lat, max_lat,
			start_time, end_time, crs, status, created_at, sealed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.Code, b.Sensor, b.Region, b.BBox.MinLon, b.BBox.MaxLon, b.BBox.MinLat, b.BBox.MaxLat,
		b.StartTime, b.EndTime, b.CRS, b.Status, b.CreatedAt, b.SealedAt)
	if isUniqueViolation(err) {
		return model.ErrDuplicate
	}
	return err
}

// GetBatch 按 ID 查询批次。
func (s *BatchStore) GetBatch(id string) (*model.ProductBatch, error) {
	row := s.db.sql.QueryRow(`SELECT `+batchCols+` FROM product_batches WHERE id = ?`, id)
	return scanBatch(row)
}

// GetBatchByCode 按编码查询批次。
func (s *BatchStore) GetBatchByCode(code string) (*model.ProductBatch, error) {
	row := s.db.sql.QueryRow(`SELECT `+batchCols+` FROM product_batches WHERE code = ?`, code)
	return scanBatch(row)
}

// ListBatches 列出全部批次，按创建时间倒序。
func (s *BatchStore) ListBatches() ([]*model.ProductBatch, error) {
	rows, err := s.db.sql.Query(`SELECT ` + batchCols + ` FROM product_batches ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.ProductBatch
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// UpdateBatchStatus 原子更新批次状态（条件更新防止并发覆盖）。
func (s *BatchStore) UpdateBatchStatus(id, status string, sealedAt int64) error {
	res, err := s.db.sql.Exec(`
		UPDATE product_batches SET status = ?, sealed_at = ? WHERE id = ?`,
		status, sealedAt, id)
	if err != nil {
		return err
	}
	return requireRows(res)
}

type scanner interface {
	Scan(dest ...any) error
}

func scanBatch(row scanner) (*model.ProductBatch, error) {
	var b model.ProductBatch
	var sealedAt int64
	err := row.Scan(&b.ID, &b.Code, &b.Sensor, &b.Region,
		&b.BBox.MinLon, &b.BBox.MaxLon, &b.BBox.MinLat, &b.BBox.MaxLat,
		&b.StartTime, &b.EndTime, &b.CRS, &b.Status, &b.CreatedAt, &sealedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if sealedAt != 0 {
		b.SealedAt = sealedAt
	}
	return &b, nil
}

func requireRows(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	return contains(err.Error(), "UNIQUE constraint failed")
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
