package store

import (
	"database/sql"
	"errors"

	"task271-atmolineage/internal/model"
)

// ParameterStore 提供大气参数记录的持久化操作。
type ParameterStore struct {
	db *DB
}

// NewParameterStore 构造参数仓库。
func NewParameterStore(db *DB) *ParameterStore {
	return &ParameterStore{db: db}
}

const paramCols = `id, param_code, param_type, source_product, version,
	valid_from, valid_to, min_lon, max_lon, min_lat, max_lat, crs,
	aod_value, aod_uncertainty, wv_value, wv_uncertainty, status, note, created_at, excluded_at`

// CreateParameter 插入参数；参数编码+版本冲突返回 ErrDuplicate。
func (s *ParameterStore) CreateParameter(p *model.AtmosParameter) error {
	_, err := s.db.sql.Exec(`
		INSERT INTO atmos_parameters (id, param_code, param_type, source_product, version,
			valid_from, valid_to, min_lon, max_lon, min_lat, max_lat, crs,
			aod_value, aod_uncertainty, wv_value, wv_uncertainty, status, note, created_at, excluded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.ParamCode, p.ParamType, p.SourceProduct, p.Version,
		p.ValidFrom, p.ValidTo, p.BBox.MinLon, p.BBox.MaxLon, p.BBox.MinLat, p.BBox.MaxLat, p.CRS,
		p.AODValue, p.AODUncertainty, p.WVValue, p.WVUncertainty, p.Status, p.Note, p.CreatedAt, p.ExcludedAt)
	if isUniqueViolation(err) {
		return model.ErrDuplicate
	}
	return err
}

// GetParameter 按 ID 查询参数。
func (s *ParameterStore) GetParameter(id string) (*model.AtmosParameter, error) {
	row := s.db.sql.QueryRow(`SELECT `+paramCols+` FROM atmos_parameters WHERE id = ?`, id)
	return scanParam(row)
}

// GetParameterByKey 按编码+版本查询。
func (s *ParameterStore) GetParameterByKey(code, version string) (*model.AtmosParameter, error) {
	row := s.db.sql.QueryRow(`SELECT `+paramCols+` FROM atmos_parameters WHERE param_code = ? AND version = ?`, code, version)
	return scanParam(row)
}

// ListParameters 列出全部参数，可按状态过滤。
func (s *ParameterStore) ListParameters(status string) ([]*model.AtmosParameter, error) {
	q := `SELECT ` + paramCols + ` FROM atmos_parameters`
	args := []any{}
	if status != "" {
		q += ` WHERE status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY created_at`
	rows, err := s.db.sql.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.AtmosParameter
	for rows.Next() {
		p, err := scanParam(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListActiveParameters 列出给定时刻仍有效、未被排除且未被判定
// 空间不符的参数。spatial_mismatch 表示参数相对批次范围不相交，
// 不再参与任何条带的候选匹配。excluded 参数已被人工隔离，
// 即使仍在有效期内也不得重新进入候选集，否则隔离会在重跑追溯后失效。
func (s *ParameterStore) ListActiveParameters(at int64) ([]*model.AtmosParameter, error) {
	rows, err := s.db.sql.Query(`
		SELECT `+paramCols+` FROM atmos_parameters
		WHERE status NOT IN (?, ?, ?) AND valid_from <= ? AND valid_to >= ?`,
		model.ParamExpired, model.ParamSpatialMismatch, model.ParamExcluded, at, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.AtmosParameter
	for rows.Next() {
		p, err := scanParam(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpdateParamStatus 更新参数状态与备注。
func (s *ParameterStore) UpdateParamStatus(id, status, note string, excludedAt int64) error {
	res, err := s.db.sql.Exec(`UPDATE atmos_parameters SET status = ?, note = ?, excluded_at = ? WHERE id = ?`,
		status, note, excludedAt, id)
	if err != nil {
		return err
	}
	return requireRows(res)
}

// MarkAllExpiredByTime 将有效期已结束的参数统一置为过期（幂等）。
// 返回被更新的行数，供传播前状态收敛使用。
func (s *ParameterStore) MarkAllExpiredByTime(at int64) (int64, error) {
	res, err := s.db.sql.Exec(`
		UPDATE atmos_parameters SET status = ?, note = 'auto: valid_to passed'
		WHERE status NOT IN (?, ?) AND valid_to < ?`,
		model.ParamExpired, model.ParamExcluded, model.ParamExpired, at)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func scanParam(row scanner) (*model.AtmosParameter, error) {
	var p model.AtmosParameter
	var excludedAt int64
	err := row.Scan(&p.ID, &p.ParamCode, &p.ParamType, &p.SourceProduct, &p.Version,
		&p.ValidFrom, &p.ValidTo, &p.BBox.MinLon, &p.BBox.MaxLon, &p.BBox.MinLat, &p.BBox.MaxLat, &p.CRS,
		&p.AODValue, &p.AODUncertainty, &p.WVValue, &p.WVUncertainty,
		&p.Status, &p.Note, &p.CreatedAt, &excludedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if excludedAt != 0 {
		p.ExcludedAt = excludedAt
	}
	return &p, nil
}
