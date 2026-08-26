package store

import (
	"database/sql"
	"errors"

	"task271-atmolineage/internal/model"
)

// EdgeStore 提供谱系边的持久化操作。
type EdgeStore struct {
	db *DB
}

// NewEdgeStore 构造谱系边仓库。
func NewEdgeStore(db *DB) *EdgeStore {
	return &EdgeStore{db: db}
}

const edgeCols = `id, strip_id, param_id, match_kind, match_score, status, created_at, confirmed_at, replaced_by`

// edgeColsPrefixed 是 JOIN 场景下带别名前缀的列清单，避免与
// image_strips 的同名列（如 status）产生歧义。
const edgeColsPrefixed = `e.id, e.strip_id, e.param_id, e.match_kind, e.match_score, e.status, e.created_at, e.confirmed_at, e.replaced_by`

// CreateEdge 插入谱系边；同条带-参数对唯一冲突返回 ErrDuplicate。
func (s *EdgeStore) CreateEdge(e *model.LineageEdge) error {
	_, err := s.db.sql.Exec(`
		INSERT INTO lineage_edges (id, strip_id, param_id, match_kind, match_score, status, created_at, confirmed_at, replaced_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.StripID, e.ParamID, e.MatchKind, e.MatchScore, e.Status, e.CreatedAt, e.ConfirmedAt, e.ReplacedBy)
	if isUniqueViolation(err) {
		return model.ErrDuplicate
	}
	return err
}

// GetEdge 按 ID 查询谱系边。
func (s *EdgeStore) GetEdge(id string) (*model.LineageEdge, error) {
	row := s.db.sql.QueryRow(`SELECT `+edgeCols+` FROM lineage_edges WHERE id = ?`, id)
	return scanEdge(row)
}

// GetEdgeByPair 按条带+参数查询已有边。
func (s *EdgeStore) GetEdgeByPair(stripID, paramID string) (*model.LineageEdge, error) {
	row := s.db.sql.QueryRow(`SELECT `+edgeCols+` FROM lineage_edges WHERE strip_id = ? AND param_id = ?`, stripID, paramID)
	return scanEdge(row)
}

// ListEdgesByStrip 列出条带下的全部谱系边。
func (s *EdgeStore) ListEdgesByStrip(stripID string) ([]*model.LineageEdge, error) {
	rows, err := s.db.sql.Query(`SELECT `+edgeCols+` FROM lineage_edges WHERE strip_id = ? ORDER BY match_score DESC`, stripID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.LineageEdge
	for rows.Next() {
		e, err := scanEdge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListActiveEdgesByBatch 列出批次下所有仍处于有效状态的谱系边。
// 通过 join image_strips 限定批次范围。
func (s *EdgeStore) ListActiveEdgesByBatch(batchID string) ([]*model.LineageEdge, error) {
	rows, err := s.db.sql.Query(`
		SELECT `+edgeColsPrefixed+` FROM lineage_edges e
		JOIN image_strips st ON st.id = e.strip_id
		WHERE st.batch_id = ? AND e.status IN (?, ?)
		ORDER BY st.acquired_at, e.match_score DESC`, batchID, model.EdgeComplete, model.EdgeConfirmed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.LineageEdge
	for rows.Next() {
		e, err := scanEdge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListAllEdges 列出全部谱系边。
func (s *EdgeStore) ListAllEdges() ([]*model.LineageEdge, error) {
	rows, err := s.db.sql.Query(`SELECT ` + edgeCols + ` FROM lineage_edges ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.LineageEdge
	for rows.Next() {
		e, err := scanEdge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// UpdateEdgeStatus 更新边状态（含确认时间与替代边）。
func (s *EdgeStore) UpdateEdgeStatus(id, status string, confirmedAt int64, replacedBy string) error {
	res, err := s.db.sql.Exec(`
		UPDATE lineage_edges SET status = ?, confirmed_at = ?, replaced_by = ? WHERE id = ?`,
		status, confirmedAt, replacedBy, id)
	if err != nil {
		return err
	}
	return requireRows(res)
}

// BreakEdgesByParam 将引用给定参数的候选/完整边全部置为断裂。
// 当参数过期或被排除时调用，是替代链断裂检测的核心写操作。
func (s *EdgeStore) BreakEdgesByParam(paramID string) (int64, error) {
	res, err := s.db.sql.Exec(`
		UPDATE lineage_edges SET status = ?
		WHERE param_id = ? AND status IN (?, ?)`,
		model.EdgeBroken, paramID, model.EdgeCandidate, model.EdgeComplete)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CountBrokenEdges 统计断裂边数量。
func (s *EdgeStore) CountBrokenEdges() (int, error) {
	var n int
	err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM lineage_edges WHERE status = ?`, model.EdgeBroken).Scan(&n)
	return n, err
}

// CountConfirmedEdges 统计确认边数量。
func (s *EdgeStore) CountConfirmedEdges() (int, error) {
	var n int
	err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM lineage_edges WHERE status = ?`, model.EdgeConfirmed).Scan(&n)
	return n, err
}

// CountEdges 统计全部边数量。
func (s *EdgeStore) CountEdges() (int, error) {
	var n int
	err := s.db.sql.QueryRow(`SELECT COUNT(*) FROM lineage_edges`).Scan(&n)
	return n, err
}

func scanEdge(row scanner) (*model.LineageEdge, error) {
	var e model.LineageEdge
	var confirmedAt int64
	err := row.Scan(&e.ID, &e.StripID, &e.ParamID, &e.MatchKind, &e.MatchScore, &e.Status,
		&e.CreatedAt, &confirmedAt, &e.ReplacedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if confirmedAt != 0 {
		e.ConfirmedAt = confirmedAt
	}
	return &e, nil
}
