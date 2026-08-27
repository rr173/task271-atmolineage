package propagate

import (
	"context"

	"task271-atmolineage/internal/model"
)

// LinearPropagator 是线性误差传播的纯计算组件，不依赖存储。
// 便于单测与离线分析复用。
type LinearPropagator struct{}

// NewLinearPropagator 构造传播器。
func NewLinearPropagator() *LinearPropagator {
	return &LinearPropagator{}
}

// Item 是传播计算单元。
type Item struct {
	ParamType        string  `json:"param_type"`
	Sensitivity      float64 `json:"sensitivity"`
	ParamUncertainty float64 `json:"param_uncertainty"`
	Contribution     float64 `json:"contribution"`
}

// BuildItems 由参数表计算误差项列表。
func (lp *LinearPropagator) BuildItems(params []*model.AtmosParameter) []Item {
	items := make([]Item, 0, len(params))
	for _, p := range params {
		s, u := p.ReflectivityUncertainty()
		items = append(items, Item{
			ParamType:        p.ParamType,
			Sensitivity:      s,
			ParamUncertainty: u,
			Contribution:     s * u,
		})
	}
	return items
}

// toItems 把值切片转为指针切片供模型层合成使用。
// 每次调用分配独立切片，避免复用包级 scratch 导致
// 不同条带的传播结果共享底层数组。
func toItems(items []Item) []*model.UncertaintyItem {
	out := make([]*model.UncertaintyItem, 0, len(items))
	for _, it := range items {
		v := it
		out = append(out, &model.UncertaintyItem{
			ParamType:        v.ParamType,
			Sensitivity:      v.Sensitivity,
			ParamUncertainty: v.ParamUncertainty,
			Contribution:     v.Contribution,
		})
	}
	return out
}

// Total 合成总不确定度：sqrt(Σ(s·u)²) + 传感器/模型基准。
func (lp *LinearPropagator) Total(items []Item) float64 {
	return model.TotalUncertainty(toItems(items))
}

// Breakdown 按参数类型聚合贡献。
func (lp *LinearPropagator) Breakdown(items []Item) []model.Breakdown {
	return model.BreakDownByType(toItems(items))
}

// AggregateByStrip 汇总批次下所有条带的传播结果，供报告使用。
type AggregateByStrip struct {
	StripID string  `json:"strip_id"`
	Total   float64 `json:"total_uncertainty"`
}

// Aggregate 读取批次内已追溯条带的总不确定度列表。
func (s *Service) Aggregate(ctx context.Context, batchID string) ([]AggregateByStrip, error) {
	strips, err := s.strips.ListStripsByBatch(batchID)
	if err != nil {
		return nil, err
	}
	out := make([]AggregateByStrip, 0, len(strips))
	for _, st := range strips {
		if st.Status != model.StripTraced && st.Status != model.StripVerified {
			continue
		}
		items, err := s.items.ListByStrip(st.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, AggregateByStrip{StripID: st.ID, Total: model.TotalUncertainty(items)})
	}
	return out, nil
}
