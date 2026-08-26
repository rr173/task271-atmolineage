package matching

import (
	"context"

	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/store"
)

// BreakRefresher 负责在参数状态变化后刷新受影响谱系边：
// 参数被排除/过期 → 引用它的候选/完整边全部置为断裂。
// 这是“替代链断裂检测”的核心写路径。
type BreakRefresher struct {
	edges  *store.EdgeStore
	params *store.ParameterStore
}

// NewBreakRefresher 构造断裂刷新器。
func NewBreakRefresher(edges *store.EdgeStore, params *store.ParameterStore) *BreakRefresher {
	return &BreakRefresher{edges: edges, params: params}
}

// RefreshForParam 将引用给定参数的所有活动边置为断裂。
// 返回断裂边数。若参数仍处于 matched/raw 状态，不执行任何操作。
func (r *BreakRefresher) RefreshForParam(ctx context.Context, paramID string) (int64, error) {
	p, err := r.params.GetParameter(paramID)
	if err != nil {
		return 0, err
	}
	switch p.Status {
	case model.ParamExpired, model.ParamSpatialMismatch, model.ParamExcluded:
	default:
		return 0, nil // 参数仍健康，无需刷新
	}
	return r.edges.BreakEdgesByParam(paramID)
}

// RefreshBatch 对批次下全部参数执行断裂刷新，返回断裂总数。
// 在参数排除批量操作后调用，保证谱系一致性。
func (r *BreakRefresher) RefreshBatch(ctx context.Context, batchID string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	edges, err := r.edges.ListActiveEdgesByBatch(batchID)
	if err != nil {
		return 0, err
	}
	paramIDs := map[string]bool{}
	for _, e := range edges {
		paramIDs[e.ParamID] = true
	}
	var total int64
	for pid := range paramIDs {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := r.RefreshForParam(ctx, pid)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// BrokenChainReport 描述一次断裂扫描的结果。
type BrokenChainReport struct {
	BrokenEdges    int `json:"broken_edges"`
	AffectedStrips int `json:"affected_strips"`
}

// ScanBrokenChains 扫描批次内全部活动边，统计当前仍断裂的边与
// 受影响条带数。用于自检与人工复核入口。
func (r *BreakRefresher) ScanBrokenChains(ctx context.Context, batchID string) (*BrokenChainReport, error) {
	edges, err := r.edges.ListActiveEdgesByBatch(batchID)
	if err != nil {
		return nil, err
	}
	rep := &BrokenChainReport{}
	strips := map[string]bool{}
	for _, e := range edges {
		if e.Status == model.EdgeBroken {
			rep.BrokenEdges++
			strips[e.StripID] = true
		}
	}
	rep.AffectedStrips = len(strips)
	return rep, nil
}
