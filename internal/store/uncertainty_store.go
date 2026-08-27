package store

import (
	"database/sql"
	"errors"

	"task271-atmolineage/internal/model"
)

// UncertaintyStore 提供不确定性项的持久化操作。
type UncertaintyStore struct {
	db *DB
}

// NewUncertaintyStore 构造不确定性仓库。
func NewUncertaintyStore(db *DB) *UncertaintyStore {
	return &UncertaintyStore{db: db}
}

// CreateItem 插入误差传播项。
func (s *UncertaintyStore) CreateItem(it *model.UncertaintyItem) error {
	_, err := s.db.sql.Exec(`
		INSERT INTO uncertainty_items (id, strip_id, edge_id, param_type, sensitivity, param_uncertainty, contribution, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		it.ID, it.StripID, it.EdgeID, it.ParamType, it.Sensitivity, it.ParamUncertainty, it.Contribution, it.CreatedAt)
	return err
}

// ListByStrip 列出条带下的全部误差项。
func (s *UncertaintyStore) ListByStrip(stripID string) ([]*model.UncertaintyItem, error) {
	rows, err := s.db.sql.Query(`SELECT id, strip_id, edge_id, param_type, sensitivity, param_uncertainty, contribution, created_at
		FROM uncertainty_items WHERE strip_id = ? ORDER BY contribution DESC`, stripID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.UncertaintyItem
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ListAll 列出全部误差项。
func (s *UncertaintyStore) ListAll() ([]*model.UncertaintyItem, error) {
	rows, err := s.db.sql.Query(`SELECT id, strip_id, edge_id, param_type, sensitivity, param_uncertainty, contribution, created_at
		FROM uncertainty_items ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.UncertaintyItem
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// DeleteByStrip 删除条带下全部误差项（重新传播前清理）。
func (s *UncertaintyStore) DeleteByStrip(stripID string) error {
	_, err := s.db.sql.Exec(`DELETE FROM uncertainty_items WHERE strip_id = ?`, stripID)
	return err
}

// DeleteByEdge 删除绑定到给定谱系边的误差项。
// 当一条边被置为断裂/替代（参数隔离时）调用：
// 该参数的贡献不应再出现在不确定度报告中。
// 按边而非整条带删除，可保留同条带下仍有效边的贡献。
func (s *UncertaintyStore) DeleteByEdge(edgeID string) error {
	_, err := s.db.sql.Exec(`DELETE FROM uncertainty_items WHERE edge_id = ?`, edgeID)
	return err
}

// CountByStrip 统计条带下误差项数量。
func (s *UncertaintyStore) CountByStrip(stripID string) (int, error) {
	var n int
	err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM uncertainty_items WHERE strip_id = ?`, stripID).Scan(&n)
	return n, err
}

func scanItem(row scanner) (*model.UncertaintyItem, error) {
	var it model.UncertaintyItem
	err := row.Scan(&it.ID, &it.StripID, &it.EdgeID, &it.ParamType,
		&it.Sensitivity, &it.ParamUncertainty, &it.Contribution, &it.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &it, nil
}
