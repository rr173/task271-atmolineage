package atmos

import (
	"context"

	"task271-atmolineage/internal/model"
)

// HealthReport 是参数模块健康报告，用于自检 API。
type HealthReport struct {
	Total      int `json:"total"`
	Raw        int `json:"raw"`
	Matched    int `json:"matched"`
	Expired    int `json:"expired"`
	Mismatched int `json:"spatial_mismatch"`
	Excluded   int `json:"excluded"`
	StaleCount int `json:"stale_count"` // 过期 + 空间不符
}

// Health 汇总参数库状态分布。
func (s *Service) Health(ctx context.Context) (*HealthReport, error) {
	all, err := s.params.ListParameters("")
	if err != nil {
		return nil, err
	}
	rep := &HealthReport{Total: len(all)}
	for _, p := range all {
		switch p.Status {
		case model.ParamRaw:
			rep.Raw++
		case model.ParamMatched:
			rep.Matched++
		case model.ParamExpired:
			rep.Expired++
			rep.StaleCount++
		case model.ParamSpatialMismatch:
			rep.Mismatched++
			rep.StaleCount++
		case model.ParamExcluded:
			rep.Excluded++
		}
	}
	return rep, nil
}

// FindByStatus 便捷查询：按状态返回参数列表。
func (s *Service) FindByStatus(ctx context.Context, status string) ([]*model.AtmosParameter, error) {
	return s.params.ListParameters(status)
}
