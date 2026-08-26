package propagate

import (
	"context"

	"task271-atmolineage/internal/model"
)

// StripReport 是单条带的不确定性报告。
type StripReport struct {
	StripID    string                   `json:"strip_id"`
	Items      []*model.UncertaintyItem `json:"items"`
	Total      float64                  `json:"total_uncertainty"`
	Breakdowns []model.Breakdown        `json:"breakdowns"`
}

// ReportForStrip 组装条带报告（仅读取，不触发传播）。
func (s *Service) ReportForStrip(ctx context.Context, stripID string) (*StripReport, error) {
	items, err := s.items.ListByStrip(stripID)
	if err != nil {
		return nil, err
	}
	return &StripReport{
		StripID:    stripID,
		Items:      items,
		Total:      model.TotalUncertainty(items),
		Breakdowns: model.BreakDownByType(items),
	}, nil
}

// BatchReport 是批次级传播汇总：总条带数、已追溯条带数、
// 平均/最大总不确定度与按参数类型聚合。
type BatchReport struct {
	BatchID       string            `json:"batch_id"`
	TracedStrips  int               `json:"traced_strips"`
	TotalStrips   int               `json:"total_strips"`
	AvgTotal      float64           `json:"avg_total_uncertainty"`
	MaxTotal      float64           `json:"max_total_uncertainty"`
	TypeAggregate []model.Breakdown `json:"type_aggregate"`
}

// ReportForBatch 汇总批次传播结果。
func (s *Service) ReportForBatch(ctx context.Context, batchID string) (*BatchReport, error) {
	agg, err := s.Aggregate(ctx, batchID)
	if err != nil {
		return nil, err
	}
	strips, err := s.strips.ListStripsByBatch(batchID)
	if err != nil {
		return nil, err
	}
	rep := &BatchReport{BatchID: batchID, TotalStrips: len(strips), TracedStrips: len(agg)}
	var sum float64
	var allItems []*model.UncertaintyItem
	for _, a := range agg {
		sum += a.Total
		if a.Total > rep.MaxTotal {
			rep.MaxTotal = a.Total
		}
		items, err := s.items.ListByStrip(a.StripID)
		if err != nil {
			return nil, err
		}
		allItems = append(allItems, items...)
	}
	if len(agg) > 0 {
		rep.AvgTotal = sum / float64(len(agg))
	}
	rep.TypeAggregate = model.BreakDownByType(allItems)
	return rep, nil
}
