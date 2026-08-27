// Package propagate 实现表面反射率不确定性的误差传播。
//
// 对每条带的活动谱系边，取参数敏感系数与不确定度计算贡献
// （contribution = sensitivity × uncertainty），随后按平方和开根
// 合成条带总不确定度。模型假设误差源相互独立。
package propagate

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/store"
)

// Service 是传播模块的服务门面。
type Service struct {
	items  *store.UncertaintyStore
	edges  *store.EdgeStore
	strips *store.StripStore
	params *store.ParameterStore
	newID  func() string
	now    func() int64
}

// New 构造传播模块服务。
func New(items *store.UncertaintyStore, edges *store.EdgeStore, strips *store.StripStore,
	params *store.ParameterStore, newID func() string, now func() int64) *Service {
	return &Service{items: items, edges: edges, strips: strips, params: params, newID: newID, now: now}
}

// PropagateStrip 对单条带执行不确定性传播：
//  1. 收集条带下 active（complete/confirmed）谱系边；
//  2. 对每条边取参数的敏感系数与不确定度，计算贡献；
//  3. 先删除该条带旧误差项，再写入新误差项（保证幂等）；
//  4. 条带状态推进为 traced。
//
// 返回 PropagationOutput（含总不确定度与按类型分解）。
func (s *Service) PropagateStrip(ctx context.Context, stripID string) (*model.PropagationOutput, error) {
	strip, err := s.strips.GetStrip(stripID)
	if err != nil {
		return nil, err
	}
	if strip.Status == model.StripVerified {
		return nil, fmt.Errorf("%w: strip %s verified", model.ErrInvalidTransition, stripID)
	}
	edges, err := s.edges.ListEdgesByStrip(stripID)
	if err != nil {
		return nil, err
	}
	active := make([]*model.LineageEdge, 0, len(edges))
	for _, e := range edges {
		if e.IsActive() {
			active = append(active, e)
		}
	}
	out := &model.PropagationOutput{StripID: stripID}
	for _, e := range active {
		p, err := s.params.GetParameter(e.ParamID)
		if err != nil {
			// 参数记录丢失（被删除/ID 失效）时直接返回未找到错误，
			// 而非对 nil 指针解引用导致崩溃。
			return nil, fmt.Errorf("%w: parameter %s referenced by edge %s",
				model.ErrNotFound, e.ParamID, e.ID)
		}
		it := &model.UncertaintyItem{
			ID:               s.newID(),
			StripID:          stripID,
			EdgeID:           e.ID,
			ParamType:        p.ParamType,
			Sensitivity:      sensitivityOf(p),
			ParamUncertainty: uncertaintyOf(p),
			Contribution:     contributionOf(p),
			CreatedAt:        s.now(),
		}
		out.Items = append(out.Items, it)
	}
	out.Total = model.TotalUncertainty(out.Items)
	out.Breakdowns = model.BreakDownByType(out.Items)

	if err := s.items.DeleteByStrip(stripID); err != nil {
		return nil, err
	}
	for _, it := range out.Items {
		if err := s.items.CreateItem(it); err != nil {
			return nil, err
		}
	}
	if err := s.strips.UpdateStripStatus(stripID, model.StripTraced); err != nil {
		return nil, err
	}
	return out, nil
}

// PropagateBatch 对批次下全部已匹配条带执行传播。
// 返回处理的条带数。单批次串行，避免同一条带传播竞争。
func (s *Service) PropagateBatch(ctx context.Context, batchID string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	strips, err := s.strips.ListStripsByBatch(batchID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, st := range strips {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		if st.Status != model.StripMatched {
			continue
		}
		if _, err := s.PropagateStrip(ctx, st.ID); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// sensitivityOf 返回参数的敏感系数 ∂ρ/∂p。
func sensitivityOf(p *model.AtmosParameter) float64 {
	s, _ := p.ReflectivityUncertainty()
	return s
}

// uncertaintyOf 返回参数不确定度 u_p。
func uncertaintyOf(p *model.AtmosParameter) float64 {
	_, u := p.ReflectivityUncertainty()
	return u
}

// contributionOf 返回传播贡献 s × u。
func contributionOf(p *model.AtmosParameter) float64 {
	s, u := p.ReflectivityUncertainty()
	return s * u
}
