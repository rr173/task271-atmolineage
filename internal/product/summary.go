package product

import (
	"context"

	"task271-atmolineage/internal/model"
)

// Summary 是批次级诊断摘要，供 API 快速浏览。
type Summary struct {
	Batch        *model.ProductBatch `json:"batch"`
	StripCount   int                 `json:"strip_count"`
	MatchedCount int                 `json:"matched_strip_count"`
	TracedCount  int                 `json:"traced_strip_count"`
}

// Summarize 汇总批次条带状态分布。
func (s *Service) Summarize(ctx context.Context, batchID string) (*Summary, error) {
	batch, err := s.batches.GetBatch(batchID)
	if err != nil {
		return nil, err
	}
	strips, err := s.strips.ListStripsByBatch(batchID)
	if err != nil {
		return nil, err
	}
	sum := &Summary{Batch: batch, StripCount: len(strips)}
	for _, st := range strips {
		switch st.Status {
		case model.StripMatched:
			sum.MatchedCount++
		case model.StripTraced, model.StripVerified:
			sum.TracedCount++
		}
	}
	return sum, nil
}
