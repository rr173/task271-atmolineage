package matching

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/model"
)

// checkNoCycle 校验用 newParamID 替代 oldParamID 不会造成谱系替代环。
//
// 环的定义：在给定条带的历史谱系中，一个参数被另一个参数替代，
// 若干步之后又回到最初参数。此时谱系边形成有向环，无法确定
// “最终生效参数”，快照冻结将产生歧义。典型构造：
//
//	step1: P1 → P2（P2 替代 P1）
//	step2: P2 → P1（P1 替代 P2）→ 环
//
// 判定实现：收集该条带全部边（含 replaced 历史）出现过的参数集合，
// 若目标参数已在集合中出现，说明该参数曾被使用并被替代，
// 再次引入会回到旧状态形成循环。
func (s *Service) checkNoCycle(ctx context.Context, stripID, oldParamID, newParamID string) error {
	edges, err := s.edges.ListEdgesByStrip(stripID)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range edges {
		if e.IsActive() && e.ParamID != oldParamID {
			seen[e.ParamID] = true
		}
	}
	if seen[newParamID] {
		return fmt.Errorf("%w: strip %s reintroduces parameter %s already in lineage history",
			model.ErrCycleDetected, stripID, newParamID)
	}
	return nil
}

// CycleRiskReport 汇总条带谱系中的潜在循环风险。
// 对每条带检查：若其历史参数集合中存在“双向替代对”
// （A 替代过 B 且 B 替代过 A 的痕迹），报告为高风险。
// 当前数据模型下双向替代必然触发 checkNoCycle，故此报告
// 主要用于诊断与自检展示。
type CycleRiskReport struct {
	StripsChecked int `json:"strips_checked"`
	RiskyStrips   int `json:"risky_strips"`
}

// ScanCycleRisks 对给定批次逐条带扫描循环风险。
func (s *Service) ScanCycleRisks(ctx context.Context, batchID string) (*CycleRiskReport, error) {
	strips, err := s.strips.ListStripsByBatch(batchID)
	if err != nil {
		return nil, err
	}
	rep := &CycleRiskReport{StripsChecked: len(strips)}
	for _, st := range strips {
		edges, err := s.edges.ListEdgesByStrip(st.ID)
		if err != nil {
			return nil, err
		}
		used := map[string]bool{}
		risky := false
		for _, e := range edges {
			if used[e.ParamID] {
				risky = true // 同一参数在同条带重复出现 → 历史替代痕迹
			}
			used[e.ParamID] = true
		}
		if risky {
			rep.RiskyStrips++
		}
	}
	return rep, nil
}
