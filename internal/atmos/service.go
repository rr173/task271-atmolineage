// Package atmos 负责大气参数记录的导入、校验与状态判定。
// 校验覆盖时间有效性、空间覆盖与 CRS 一致性；
// 状态判定基于有效期与空间匹配结果自动收敛（过期/空间不符）。
package atmos

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/store"
)

// Service 是大气参数模块的服务门面。
type Service struct {
	params *store.ParameterStore
	newID  func() string
	now    func() int64
}

// New 构造参数模块服务。
func New(params *store.ParameterStore, newID func() string, now func() int64) *Service {
	return &Service{params: params, newID: newID, now: now}
}

// ParameterInput 是导入参数的入参。
type ParameterInput struct {
	ParamCode      string     `json:"param_code"`
	ParamType      string     `json:"param_type"`
	SourceProduct  string     `json:"source_product"`
	Version        string     `json:"version"`
	ValidFrom      int64      `json:"valid_from_ms"`
	ValidTo        int64      `json:"valid_to_ms"`
	BBox           model.BBox `json:"bbox"`
	CRS            string     `json:"crs"`
	AODValue       float64    `json:"aod_value"`
	AODUncertainty float64    `json:"aod_uncertainty"`
	WVValue        float64    `json:"wv_value"`
	WVUncertainty  float64    `json:"wv_uncertainty"`
}

// Validate 执行参数入参校验：
//   - CRS 必须登记；
//   - 有效期不得倒置（拒绝参数有效期倒置）；
//   - 空间范围不得倒置；
//   - AOD/WV 不确定度必须非负。
func Validate(in ParameterInput) error {
	if !model.IsKnownCRS(in.CRS) {
		return fmt.Errorf("%w: %q", model.ErrInvalidCRS, in.CRS)
	}
	if in.ValidTo < in.ValidFrom {
		return fmt.Errorf("%w: [%d, %d]", model.ErrInvalidTimeRange, in.ValidFrom, in.ValidTo)
	}
	if in.BBox.MaxLon < in.BBox.MinLon || in.BBox.MaxLat < in.BBox.MinLat {
		return fmt.Errorf("%w: %+v", model.ErrInvalidSpatialRange, in.BBox)
	}
	if in.AODUncertainty < 0 || in.WVUncertainty < 0 {
		return fmt.Errorf("uncertainty must be non-negative")
	}
	switch in.ParamType {
	case model.ParamTypeAOD, model.ParamTypeWV, model.ParamTypeO3, model.ParamTypeRay:
	default:
		return fmt.Errorf("unknown parameter type %q", in.ParamType)
	}
	return nil
}

// ImportParameter 导入大气参数记录。
// 幂等语义：参数编码+版本已存在时返回已有记录而非报错。
// 入库后立即按当前时刻判定初始状态：
//   - 已过期 → expired；
//   - 有效期内 → raw（待匹配）。
func (s *Service) ImportParameter(ctx context.Context, in ParameterInput) (*model.AtmosParameter, bool, error) {
	if err := Validate(in); err != nil {
		return nil, false, err
	}
	if existing, err := s.params.GetParameterByKey(in.ParamCode, in.Version); err == nil {
		return existing, false, nil
	} else if err != model.ErrNotFound {
		return nil, false, err
	}
	now := s.now()
	status := model.ParamRaw
	note := ""
	if in.ValidTo < now {
		status = model.ParamExpired
		note = "imported already expired"
	}
	p := &model.AtmosParameter{
		ID:             s.newID(),
		ParamCode:      in.ParamCode,
		ParamType:      in.ParamType,
		SourceProduct:  in.SourceProduct,
		Version:        in.Version,
		ValidFrom:      in.ValidFrom,
		ValidTo:        in.ValidTo,
		BBox:           in.BBox,
		CRS:            in.CRS,
		AODValue:       in.AODValue,
		AODUncertainty: in.AODUncertainty,
		WVValue:        in.WVValue,
		WVUncertainty:  in.WVUncertainty,
		Status:         status,
		Note:           note,
		CreatedAt:      now,
	}
	if err := s.params.CreateParameter(p); err != nil {
		return nil, false, err
	}
	return p, true, nil
}

// GetParameter 查询参数。
func (s *Service) GetParameter(ctx context.Context, id string) (*model.AtmosParameter, error) {
	return s.params.GetParameter(id)
}

// ListParameters 按状态过滤列出参数。
func (s *Service) ListParameters(ctx context.Context, status string) ([]*model.AtmosParameter, error) {
	return s.params.ListParameters(status)
}

// ListActive 列出给定时刻仍有效的参数。
func (s *Service) ListActive(ctx context.Context, at int64) ([]*model.AtmosParameter, error) {
	return s.params.ListActiveParameters(at)
}

// ExcludeParameter 排除参数：将其置为 excluded 并附带原因。
// 已排除参数不可再次操作。排除后由调用方负责把相关谱系边置为断裂。
func (s *Service) ExcludeParameter(ctx context.Context, id, reason string) (*model.AtmosParameter, error) {
	p, err := s.params.GetParameter(id)
	if err != nil {
		return nil, err
	}
	if p.Status == model.ParamExcluded {
		return p, nil // 幂等
	}
	if err := p.AllowTransition(model.ParamExcluded); err != nil {
		return nil, err
	}
	if err := s.params.UpdateParamStatus(id, model.ParamExcluded, reason, s.now()); err != nil {
		return nil, err
	}
	p.Status = model.ParamExcluded
	p.Note = reason
	return p, nil
}

// ConvergeStatuses 按给定时刻收敛参数状态：
//   - 有效期已结束且未被排除 → expired；
//   - 其余保持不变。
//
// 返回被更新的参数数。在传播与谱系合并前调用，
// 保证过期参数不会继续参与候选匹配。
func (s *Service) ConvergeStatuses(ctx context.Context, at int64) (int64, error) {
	return s.params.MarkAllExpiredByTime(at)
}
