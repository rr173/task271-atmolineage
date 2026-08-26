package model

import "fmt"

// 谱系边状态机。谱系边连接一条影像条带与一个大气参数，
// 记录匹配依据与生命周期：
//
//	candidate → complete → confirmed
//	    ↘          ↘
//	    broken   replaced
const (
	EdgeCandidate = "candidate" // 候选：时空匹配通过，等待谱系合并
	EdgeComplete  = "complete"  // 完整：进入有效参数谱系
	EdgeBroken    = "broken"    // 断裂：依赖参数过期/排除导致链断裂
	EdgeReplaced  = "replaced"  // 替代：被更新的参数边替代
	EdgeConfirmed = "confirmed" // 确认：人工确认或快照发布锁定
)

// 匹配依据种类。
const (
	MatchTemporalSpatial = "temporal_spatial" // 时空联合匹配（默认）
	MatchSpatialOnly     = "spatial_only"     // 仅空间匹配（时效存疑）
	MatchReplacement     = "replacement"      // 替代链匹配
)

// LineageEdge 是条带与参数之间的谱系边。
// match_score 为空间重叠比例与时效余量的综合得分，
// 用于在多个候选参数中选择最优边。
type LineageEdge struct {
	ID          string  `json:"id"`
	StripID     string  `json:"strip_id"`
	ParamID     string  `json:"param_id"`
	MatchKind   string  `json:"match_kind"`
	MatchScore  float64 `json:"match_score"`
	Status      string  `json:"status"`
	CreatedAt   int64   `json:"created_at_ms"`
	ConfirmedAt int64   `json:"confirmed_at_ms,omitempty"`
	ReplacedBy  string  `json:"replaced_by,omitempty"`
}

// AllowTransition 校验谱系边状态流转。
func (e *LineageEdge) AllowTransition(next string) error {
	allowed := map[string][]string{
		EdgeCandidate: {EdgeComplete, EdgeBroken, EdgeReplaced},
		EdgeComplete:  {EdgeConfirmed, EdgeBroken, EdgeReplaced},
		EdgeBroken:    {EdgeReplaced},
		EdgeReplaced:  {},
		EdgeConfirmed: {},
	}
	ok := false
	for _, st := range allowed[e.Status] {
		if st == next {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("%w: edge %s -> %s", ErrInvalidTransition, e.Status, next)
	}
	return nil
}

// IsActive 返回边是否仍处于有效谱系中。
func (e *LineageEdge) IsActive() bool {
	return e.Status == EdgeComplete || e.Status == EdgeConfirmed
}
