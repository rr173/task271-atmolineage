package lineage

import (
	"context"

	"task271-atmolineage/internal/model"
)

// freezeEdges 把批次下全部活动谱系边冻结为快照记录。
// 冻结内容与实时边解耦：即使后续参数被替换或边断裂，
// 已发布快照内的冻结记录保持不变，保证产品谱系可追溯。
// 返回冻结边数。
func (s *Service) freezeEdges(ctx context.Context, snap *model.LineageSnapshot) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	edges, err := s.edges.ListActiveEdgesByBatch(snap.BatchID)
	if err != nil {
		return 0, err
	}
	frozen := 0
	for _, e := range edges {
		if err := ctx.Err(); err != nil {
			return frozen, err
		}
		if !e.IsActive() {
			continue
		}
		strip, err := s.strips.GetStrip(e.StripID)
		if err != nil {
			return frozen, err
		}
		param, err := s.params.GetParameter(e.ParamID)
		if err != nil {
			return frozen, err
		}
		se := &model.SnapshotEdge{
			SnapshotID:   snap.ID,
			EdgeID:       e.ID,
			StripCode:    strip.StripCode,
			ParamCode:    param.ParamCode,
			ParamType:    param.ParamType,
			ParamVersion: param.Version,
			EdgeStatus:   e.Status,
			MatchScore:   e.MatchScore,
		}
		if err := s.snapshots.FreezeEdge(se); err != nil {
			return frozen, err
		}
		frozen++
	}
	return frozen, nil
}

// FrozenEdges 读取快照冻结的全部边记录。
func (s *Service) FrozenEdges(ctx context.Context, snapshotID string) ([]*model.SnapshotEdge, error) {
	snap, err := s.snapshots.GetSnapshot(snapshotID)
	if err != nil {
		return nil, err
	}
	edges, err := s.edges.ListActiveEdgesByBatch(snap.BatchID)
	if err != nil {
		return nil, err
	}
	out := make([]*model.SnapshotEdge, 0, len(edges))
	for _, e := range edges {
		strip, err := s.strips.GetStrip(e.StripID)
		if err != nil {
			return nil, err
		}
		param, err := s.params.GetParameter(e.ParamID)
		if err != nil {
			return nil, err
		}
		out = append(out, &model.SnapshotEdge{
			SnapshotID: snap.ID, EdgeID: e.ID, StripCode: strip.StripCode,
			ParamCode: param.ParamCode, ParamType: param.ParamType, ParamVersion: param.Version,
			EdgeStatus: e.Status, MatchScore: e.MatchScore,
		})
	}
	return out, nil
}

// Trace 查询某条带在给定快照版本中的参数谱系。
// 按 strip_code 精确匹配冻结边，返回参数编码、类型、版本与边状态。
type TraceEntry struct {
	StripCode    string  `json:"strip_code"`
	ParamCode    string  `json:"param_code"`
	ParamType    string  `json:"param_type"`
	ParamVersion string  `json:"param_version"`
	EdgeStatus   string  `json:"edge_status"`
	MatchScore   float64 `json:"match_score"`
}

// TraceStrip 从快照冻结边中追溯单条带的参数谱系。
func (s *Service) TraceStrip(ctx context.Context, snapshotID, stripCode string) ([]TraceEntry, error) {
	frozen, err := s.FrozenEdges(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	out := make([]TraceEntry, 0, len(frozen))
	for _, e := range frozen {
		if e.StripCode != stripCode {
			continue
		}
		out = append(out, TraceEntry{
			StripCode: e.StripCode, ParamCode: e.ParamCode, ParamType: e.ParamType,
			ParamVersion: e.ParamVersion, EdgeStatus: e.EdgeStatus, MatchScore: e.MatchScore,
		})
	}
	return out, nil
}
