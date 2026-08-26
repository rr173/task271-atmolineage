package model

import "fmt"

// 谱系快照状态机：
//
//	draft → published → superseded
const (
	SnapshotDraft      = "draft"      // 草稿：可编辑
	SnapshotPublished  = "published"  // 发布：不可变，冻结参数基准
	SnapshotSuperseded = "superseded" // 替代：被新版本快照取代
)

// LineageSnapshot 是产品批次在某版本下的参数谱系快照。
// 快照发布后冻结所有边与参数基准：任何后续参数更换或排除
// 都不会改变已发布快照的内容，只能通过发布新版本快照替代它。
type LineageSnapshot struct {
	ID           string `json:"id"`
	BatchID      string `json:"batch_id"`
	Version      int    `json:"version"`
	Label        string `json:"label"`
	Status       string `json:"status"`
	CreatedAt    int64  `json:"created_at_ms"`
	PublishedAt  int64  `json:"published_at_ms,omitempty"`
	SupersededBy string `json:"superseded_by,omitempty"`
}

// AllowTransition 校验快照状态流转。
func (s *LineageSnapshot) AllowTransition(next string) error {
	allowed := map[string][]string{
		SnapshotDraft:      {SnapshotPublished},
		SnapshotPublished:  {SnapshotSuperseded},
		SnapshotSuperseded: {},
	}
	ok := false
	for _, st := range allowed[s.Status] {
		if st == next {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("%w: snapshot %s -> %s", ErrInvalidTransition, s.Status, next)
	}
	return nil
}

// SnapshotEdge 是快照冻结的边副本。
// 与 LineageEdge 解耦：即使原边后续被替代或断裂，
// 快照中的冻结记录保持不变，保证产品谱系可追溯。
type SnapshotEdge struct {
	SnapshotID   string  `json:"snapshot_id"`
	EdgeID       string  `json:"edge_id"`
	StripCode    string  `json:"strip_code"`
	ParamCode    string  `json:"param_code"`
	ParamType    string  `json:"param_type"`
	ParamVersion string  `json:"param_version"`
	EdgeStatus   string  `json:"edge_status"`
	MatchScore   float64 `json:"match_score"`
}

// FreezeKey 返回冻结边唯一键（快照内边 ID）。
func (e *SnapshotEdge) FreezeKey() string {
	return fmt.Sprintf("%s:%s", e.SnapshotID, e.EdgeID)
}
