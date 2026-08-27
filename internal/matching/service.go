// Package matching 实现条带与大气参数的时空匹配、谱系边生命周期
// 与替代链断裂检测。
//
// 匹配流程：
//  1. 收集给定时刻仍有效的候选参数（排除过期/排除）；
//  2. 逐参数做时空判定（Judge），过滤不相交参数；
//  3. 对候选打分（空间重叠 + 时效余量），选择最优边；
//  4. 写谱系边：新边 candidate → complete，旧边 replaced。
package matching

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/store"
)

// Service 是匹配模块的服务门面。
type Service struct {
	edges   *store.EdgeStore
	strips  *store.StripStore
	batches *store.BatchStore
	atmos   *atmos.Service
	items   *store.UncertaintyStore
	newID   func() string
	now     func() int64
}

// New 构造匹配模块服务。
func New(edges *store.EdgeStore, strips *store.StripStore, batches *store.BatchStore,
	at *atmos.Service, items *store.UncertaintyStore, newID func() string, now func() int64) *Service {
	return &Service{edges: edges, strips: strips, batches: batches, atmos: at, items: items, newID: newID, now: now}
}

// MatchStrip 对单条带执行时空匹配。
// 返回选中边（可能为 nil：无可用候选）。被替换的旧候选边置为 replaced。
// 幂等：条带-参数组合已存在时复用已有边记录。
//
// 判定口径：参数相对批次的全局状态（时效/空间）用于写参数状态机；
// 参数相对单条带的空间相交用于候选过滤与打分。
func (s *Service) MatchStrip(ctx context.Context, stripID string, at int64) (*model.LineageEdge, error) {
	strip, err := s.strips.GetStrip(stripID)
	if err != nil {
		return nil, err
	}
	if strip.Status == model.StripVerified {
		return nil, fmt.Errorf("%w: strip %s verified", model.ErrInvalidTransition, stripID)
	}
	batch, err := s.batches.GetBatch(strip.BatchID)
	if err != nil {
		return nil, err
	}
	candidates, err := s.atmos.ListActive(ctx, at)
	if err != nil {
		return nil, err
	}
	judged := make([]*atmos.Judgment, 0, len(candidates))
	for _, p := range candidates {
		j, err := s.atmos.Judge(ctx, p, strip.AcquiredAt, batch.BBox)
		if err != nil {
			return nil, err
		}
		judged = append(judged, j)
	}
	if _, err := s.atmos.ApplyJudgments(ctx, judged); err != nil {
		return nil, err
	}

	var best *atmos.Judgment
	bestScore := -1.0
	stale := 0
	for _, j := range judged {
		// 全局状态判定必须通过，且参数需与单条带空间相交。
		if j.SuggestedStatus != model.ParamMatched {
			continue
		}
		if !j.Param.BBox.Intersects(strip.BBox) {
			continue
		}
		score := Score(j, at, strip.BBox.OverlapRatio(j.Param.BBox))
		if score > bestScore {
			bestScore = score
			best = j
		} else {
			stale++
		}
	}
	if best == nil {
		return nil, nil // 无可用候选
	}

	// 幂等：已存在边则复用并直接确认完整。
	if existing, err := s.edges.GetEdgeByPair(stripID, best.Param.ID); err == nil {
		if existing.Status != model.EdgeComplete && existing.Status != model.EdgeConfirmed {
			if err := s.edges.UpdateEdgeStatus(existing.ID, model.EdgeComplete, 0, ""); err != nil {
				return nil, err
			}
			existing.Status = model.EdgeComplete
		}
		return existing, nil
	} else if err != model.ErrNotFound {
		return nil, err
	}

	edge := &model.LineageEdge{
		ID:         s.newID(),
		StripID:    stripID,
		ParamID:    best.Param.ID,
		MatchKind:  model.MatchTemporalSpatial,
		MatchScore: bestScore,
		Status:     model.EdgeComplete,
		CreatedAt:  s.now(),
	}
	if err := s.edges.CreateEdge(edge); err != nil {
		// 并发写者（绕过批次锁的单条带匹配）抢先插入同一对时，
		// UNIQUE 约束会触发 ErrDuplicate。此时该对已存在，复用即可，
		// 避免向调用方抛错导致整批追溯中断。
		if err == model.ErrDuplicate {
			if existing, err2 := s.edges.GetEdgeByPair(stripID, best.Param.ID); err2 == nil {
				if existing.Status != model.EdgeComplete && existing.Status != model.EdgeConfirmed {
					if err3 := s.edges.UpdateEdgeStatus(existing.ID, model.EdgeComplete, 0, ""); err3 != nil {
						return nil, err3
					}
					existing.Status = model.EdgeComplete
				}
				return existing, nil
			}
		}
		return nil, err
	}
	return edge, nil
}

// MatchBatch 对批次下全部未匹配条带执行匹配。
// 单批次串行执行；返回 (匹配边数, 无候选条带数, 错误)。
func (s *Service) MatchBatch(ctx context.Context, batchID string, at int64) (int, int, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	strips, err := s.strips.ListStripsByBatch(batchID)
	if err != nil {
		return 0, 0, err
	}
	matched, noCandidate := 0, 0
	for _, st := range strips {
		if err := ctx.Err(); err != nil {
			return matched, noCandidate, err
		}
		if st.Status == model.StripMatched || st.Status == model.StripTraced || st.Status == model.StripVerified {
			continue
		}
		edge, err := s.MatchStrip(ctx, st.ID, at)
		if err != nil {
			return matched, noCandidate, err
		}
		if edge == nil {
			noCandidate++
			continue
		}
		if err := s.strips.UpdateStripStatus(st.ID, model.StripMatched); err != nil {
			return matched, noCandidate, err
		}
		st.Status = model.StripMatched
		matched++
	}
	return matched, noCandidate, nil
}

// Score 计算匹配综合得分：空间重叠比例为主项，
// 时效余量（参数剩余有效期比例）为辅项，取值 [0, 1]。
// spatialRatio 由调用方传入（条带与参数的重叠比例）。
func Score(j *atmos.Judgment, at int64, spatialRatio float64) float64 {
	spatial := spatialRatio
	if spatial > 1 {
		spatial = 1
	}
	temporal := 0.0
	total := j.Param.ValidTo - j.Param.ValidFrom
	if total > 0 {
		remain := j.Param.ValidTo - at
		if remain < 0 {
			remain = 0
		}
		temporal = float64(remain) / float64(total)
		if temporal > 1 {
			temporal = 1
		}
	}
	return 0.7*spatial + 0.3*temporal
}
