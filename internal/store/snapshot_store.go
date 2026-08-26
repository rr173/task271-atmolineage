package store

import (
	"database/sql"
	"errors"

	"task271-atmolineage/internal/model"
)

// SnapshotStore 提供谱系快照与冻结边的持久化操作。
type SnapshotStore struct {
	db *DB
}

// NewSnapshotStore 构造快照仓库。
func NewSnapshotStore(db *DB) *SnapshotStore {
	return &SnapshotStore{db: db}
}

// CreateSnapshot 创建谱系快照（草稿）。
func (s *SnapshotStore) CreateSnapshot(snap *model.LineageSnapshot) error {
	_, err := s.db.sql.Exec(`
		INSERT INTO lineage_snapshots (id, batch_id, version, label, status, created_at, published_at, superseded_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		snap.ID, snap.BatchID, snap.Version, snap.Label, snap.Status, snap.CreatedAt, snap.PublishedAt, snap.SupersededBy)
	return err
}

// GetSnapshot 按 ID 查询快照。
func (s *SnapshotStore) GetSnapshot(id string) (*model.LineageSnapshot, error) {
	row := s.db.sql.QueryRow(`SELECT id, batch_id, version, label, status, created_at, published_at, superseded_by
		FROM lineage_snapshots WHERE id = ?`, id)
	return scanSnapshot(row)
}

// NextVersion 返回批次下一个快照版本号（从 1 起）。
func (s *SnapshotStore) NextVersion(batchID string) (int, error) {
	var v sql.NullInt64
	err := s.db.sql.QueryRow(`SELECT MAX(version) FROM lineage_snapshots WHERE batch_id = ?`, batchID).Scan(&v)
	if err != nil {
		return 0, err
	}
	if !v.Valid {
		return 1, nil
	}
	return int(v.Int64) + 1, nil
}

// ListSnapshotsByBatch 列出批次下全部快照。
func (s *SnapshotStore) ListSnapshotsByBatch(batchID string) ([]*model.LineageSnapshot, error) {
	rows, err := s.db.sql.Query(`SELECT id, batch_id, version, label, status, created_at, published_at, superseded_by
		FROM lineage_snapshots WHERE batch_id = ? ORDER BY version DESC`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.LineageSnapshot
	for rows.Next() {
		snap, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

// ListSnapshots 列出全部快照。
func (s *SnapshotStore) ListSnapshots() ([]*model.LineageSnapshot, error) {
	rows, err := s.db.sql.Query(`SELECT id, batch_id, version, label, status, created_at, published_at, superseded_by
		FROM lineage_snapshots ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.LineageSnapshot
	for rows.Next() {
		snap, err := scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

// UpdateSnapshotStatus 更新快照状态（发布/替代）。
func (s *SnapshotStore) UpdateSnapshotStatus(id, status string, publishedAt int64, supersededBy string) error {
	res, err := s.db.sql.Exec(`
		UPDATE lineage_snapshots SET status = ?, published_at = ?, superseded_by = ? WHERE id = ?`,
		status, publishedAt, supersededBy, id)
	if err != nil {
		return err
	}
	return requireRows(res)
}

// CountSnapshots 统计快照总数。
func (s *SnapshotStore) CountSnapshots() (int, error) {
	var n int
	err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM lineage_snapshots`).Scan(&n)
	return n, err
}

// CountPublishedSnapshots 统计已发布快照数。
func (s *SnapshotStore) CountPublishedSnapshots() (int, error) {
	var n int
	err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM lineage_snapshots WHERE status = ?`, model.SnapshotPublished).Scan(&n)
	return n, err
}

// FreezeEdge 写入一条快照冻结边（幂等：同快照内边 ID 唯一）。
func (s *SnapshotStore) FreezeEdge(se *model.SnapshotEdge) error {
	_, err := s.db.sql.Exec(`
		INSERT OR IGNORE INTO snapshot_edges (snapshot_id, edge_id, strip_code, param_code, param_type, param_version, edge_status, match_score)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		se.SnapshotID, se.EdgeID, se.StripCode, se.ParamCode, se.ParamType, se.ParamVersion, se.EdgeStatus, se.MatchScore)
	return err
}

// ListSnapshotEdges 列出快照冻结的全部边。
func (s *SnapshotStore) ListSnapshotEdges(snapshotID string) ([]*model.SnapshotEdge, error) {
	rows, err := s.db.sql.Query(`SELECT snapshot_id, edge_id, strip_code, param_code, param_type, param_version, edge_status, match_score
		FROM snapshot_edges WHERE snapshot_id = ? ORDER BY strip_code`, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.SnapshotEdge
	for rows.Next() {
		var se model.SnapshotEdge
		if err := rows.Scan(&se.SnapshotID, &se.EdgeID, &se.StripCode, &se.ParamCode,
			&se.ParamType, &se.ParamVersion, &se.EdgeStatus, &se.MatchScore); err != nil {
			return nil, err
		}
		out = append(out, &se)
	}
	return out, rows.Err()
}

func scanSnapshot(row scanner) (*model.LineageSnapshot, error) {
	var s model.LineageSnapshot
	var publishedAt int64
	err := row.Scan(&s.ID, &s.BatchID, &s.Version, &s.Label, &s.Status, &s.CreatedAt, &publishedAt, &s.SupersededBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if publishedAt != 0 {
		s.PublishedAt = publishedAt
	}
	return &s, nil
}
