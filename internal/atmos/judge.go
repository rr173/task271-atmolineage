package atmos

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/model"
)

// Judgment 是参数与批次关系的空间与时效判定结果。
// 参数状态机中的 expired/spatial_mismatch 表达的是参数相对
// 整个批次的全局关系，因此判定以批次 bbox 与采集时间窗为基准。
type Judgment struct {
	Param           *model.AtmosParameter `json:"param"`
	TemporalOK      bool                  `json:"temporal_ok"`
	SpatialOK       bool                  `json:"spatial_ok"`
	OverlapRatio    float64               `json:"overlap_ratio"`
	SuggestedStatus string                `json:"suggested_status"`
}

// Judge 判断单个参数相对批次的时效与空间关系：
//   - 采集时刻不在有效期内 → temporal 不通过，建议 expired；
//   - 覆盖区域与批次边界框不相交 → spatial 不通过，建议 spatial_mismatch；
//   - 两者都通过 → 建议 matched。
//
// 注意：OverlapRatio 是参数与批次范围的重叠比例，用于全局状态判定；
// 单条带级别的空间相交由 matching 包另行计算（候选过滤与打分）。
func (s *Service) Judge(ctx context.Context, p *model.AtmosParameter, acquiredAt int64, batchBBox model.BBox) (*Judgment, error) {
	j := &Judgment{Param: p, OverlapRatio: batchBBox.OverlapRatio(p.BBox)}
	if !p.EffectiveAt(acquiredAt) {
		j.TemporalOK = false
		j.SpatialOK = j.OverlapRatio > 0
		j.SuggestedStatus = model.ParamExpired
		return j, nil
	}
	j.TemporalOK = true
	if j.OverlapRatio <= 0 {
		j.SpatialOK = false
		j.SuggestedStatus = model.ParamSpatialMismatch
		return j, nil
	}
	j.SpatialOK = true
	j.SuggestedStatus = model.ParamMatched
	return j, nil
}

// ApplyJudgments 将判定结果写回参数状态：
//   - 判定 matched 但当前为 raw → 升为 matched；
//   - 判定 expired/spatial_mismatch 且当前不是更强状态 → 更新状态并记录原因。
//
// 返回 (更新数, 错误)。跳过 excluded 参数（人工排除优先）。
func (s *Service) ApplyJudgments(ctx context.Context, j []*Judgment) (int, error) {
	updated := 0
	for _, jd := range j {
		p := jd.Param
		if p.Status == model.ParamExcluded {
			continue
		}
		switch jd.SuggestedStatus {
		case model.ParamMatched:
			if p.Status == model.ParamRaw {
				if err := p.AllowTransition(model.ParamMatched); err != nil {
					return updated, fmt.Errorf("judge param %s: %w", p.ID, err)
				}
				if err := s.params.UpdateParamStatus(p.ID, model.ParamMatched, "", 0); err != nil {
					return updated, err
				}
				p.Status = model.ParamMatched
				updated++
			}
		case model.ParamExpired, model.ParamSpatialMismatch:
			if p.Status != model.ParamExpired && p.Status != model.ParamSpatialMismatch {
				note := "judged: " + jd.SuggestedStatus
				if err := p.AllowTransition(jd.SuggestedStatus); err != nil {
					return updated, fmt.Errorf("judge param %s: %w", p.ID, err)
				}
				if err := s.params.UpdateParamStatus(p.ID, jd.SuggestedStatus, note, 0); err != nil {
					return updated, err
				}
				p.Status = jd.SuggestedStatus
				updated++
			}
		}
	}
	return updated, nil
}
