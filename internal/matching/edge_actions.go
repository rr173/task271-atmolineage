package matching

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/store"
)

// EdgeAction 是谱系边人工裁决请求。
type EdgeAction struct {
	EdgeID string `json:"edge_id"`
	Action string `json:"action"` // confirm | replace | break
	// ReplaceParamID 在 replace 动作下指定替代参数。
	ReplaceParamID string `json:"replace_param_id,omitempty"`
}

// ConfirmEdge 人工确认谱系边：candidate/complete → confirmed。
// 确认时间戳落库，快照发布只冻结 confirmed/complete 边。
func (s *Service) ConfirmEdge(ctx context.Context, act EdgeAction) (*model.LineageEdge, error) {
	edge, err := s.edges.GetEdge(act.EdgeID)
	if err != nil {
		return nil, err
	}
	if !edge.IsActive() && edge.Status != model.EdgeCandidate {
		return nil, fmt.Errorf("%w: edge %s status %s", model.ErrInvalidTransition, edge.ID, edge.Status)
	}
	if err := s.edges.UpdateEdgeStatus(edge.ID, model.EdgeConfirmed, s.now(), ""); err != nil {
		return nil, err
	}
	edge.Status = model.EdgeConfirmed
	edge.ConfirmedAt = s.now()
	return edge, nil
}

// ReplaceEdge 用替代参数替换现有边的参数：
//  1. 校验替代参数可用（未被排除、时间有效、空间相交）；
//  2. 校验不产生替代环（cycle.go）；
//  3. 旧边 → replaced，写入 replaced_by；
//  4. 新边 candidate → complete。
func (s *Service) ReplaceEdge(ctx context.Context, act EdgeAction, paramStore *store.ParameterStore, at int64) (*model.LineageEdge, error) {
	old, err := s.edges.GetEdge(act.EdgeID)
	if err != nil {
		return nil, err
	}
	if act.ReplaceParamID == "" {
		return nil, fmt.Errorf("replace action requires replace_param_id")
	}
	if old.ParamID == act.ReplaceParamID {
		return nil, fmt.Errorf("replacement parameter equals current parameter")
	}
	repl, err := paramStore.GetParameter(act.ReplaceParamID)
	if err != nil {
		return nil, err
	}
	if repl.Status == model.ParamExcluded {
		return nil, fmt.Errorf("%w: %s", model.ErrParamExcluded, repl.ID)
	}
	if !repl.EffectiveAt(at) {
		return nil, fmt.Errorf("replacement parameter %s not effective at %d", repl.ID, at)
	}
	strip, err := s.strips.GetStrip(old.StripID)
	if err != nil {
		return nil, err
	}
	if !repl.BBox.Intersects(strip.BBox) {
		return nil, fmt.Errorf("%w: replacement parameter %s does not cover strip %s",
			model.ErrInvalidSpatialRange, repl.ID, strip.ID)
	}
	if err := s.checkNoCycle(ctx, old.StripID, old.ParamID, act.ReplaceParamID); err != nil {
		return nil, err
	}
	if err := s.edges.UpdateEdgeStatus(old.ID, model.EdgeReplaced, 0, act.ReplaceParamID); err != nil {
		return nil, err
	}
	newEdge := &model.LineageEdge{
		ID:         s.newID(),
		StripID:    old.StripID,
		ParamID:    act.ReplaceParamID,
		MatchKind:  model.MatchReplacement,
		MatchScore: old.MatchScore,
		Status:     model.EdgeComplete,
		CreatedAt:  s.now(),
	}
	if err := s.edges.CreateEdge(newEdge); err != nil {
		// 新边写入失败时回滚旧边，避免谱系停在「已替代但无后继」。
		_ = s.edges.UpdateEdgeStatus(old.ID, old.Status, old.ConfirmedAt, old.ReplacedBy)
		return nil, fmt.Errorf("create replacement edge: %w", err)
	}
	if s.items != nil {
		if err := s.items.DeleteByStrip(old.StripID); err != nil {
			return nil, err
		}
	}
	if strip.Status == model.StripTraced {
		if err := s.strips.UpdateStripStatus(old.StripID, model.StripMatched); err != nil {
			return nil, err
		}
	}
	return newEdge, nil
}

// BreakEdge 人工把边置为断裂（隔离异常参数时使用）。
func (s *Service) BreakEdge(ctx context.Context, edgeID string) (*model.LineageEdge, error) {
	edge, err := s.edges.GetEdge(edgeID)
	if err != nil {
		return nil, err
	}
	if err := s.edges.UpdateEdgeStatus(edge.ID, model.EdgeBroken, 0, ""); err != nil {
		return nil, err
	}
	edge.Status = model.EdgeBroken
	return edge, nil
}
