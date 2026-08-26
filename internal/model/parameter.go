package model

import "fmt"

// 大气参数类型。大气校正依赖的气溶胶与水汽是反射率不确定性的
// 主要来源，其余类型（臭氧、瑞利）作为次要贡献参与传播。
const (
	ParamTypeAOD = "aod" // 气溶胶光学厚度
	ParamTypeWV  = "wv"  // 可降水量（水汽柱）
	ParamTypeO3  = "o3"  // 臭氧柱浓度
	ParamTypeRay = "ray" // 瑞利光学厚度
)

// 大气参数状态机：
//
//	raw → matched → excluded
//	  ↘    ↘
//	  expired   spatial_mismatch
const (
	ParamRaw             = "raw"              // 原始：已入库未参与匹配
	ParamMatched         = "matched"          // 已匹配：参与至少一条谱系边
	ParamExpired         = "expired"          // 过期：有效期已结束
	ParamSpatialMismatch = "spatial_mismatch" // 空间不符：覆盖区域与批次不符
	ParamExcluded        = "excluded"         // 排除：被人工隔离，不再参与匹配
)

// AtmosParameter 是大气校正参数记录。
// 参数带来源产品、版本与有效期（valid_from/valid_to，Unix 毫秒），
// 携带典型值（AOD/WV）及其不确定度，用于线性误差传播。
type AtmosParameter struct {
	ID             string  `json:"id"`
	ParamCode      string  `json:"param_code"`
	ParamType      string  `json:"param_type"`
	SourceProduct  string  `json:"source_product"`
	Version        string  `json:"version"`
	ValidFrom      int64   `json:"valid_from_ms"`
	ValidTo        int64   `json:"valid_to_ms"`
	BBox           BBox    `json:"bbox"`
	CRS            string  `json:"crs"`
	AODValue       float64 `json:"aod_value"`
	AODUncertainty float64 `json:"aod_uncertainty"`
	WVValue        float64 `json:"wv_value"`
	WVUncertainty  float64 `json:"wv_uncertainty"`
	Status         string  `json:"status"`
	Note           string  `json:"note"`
	CreatedAt      int64   `json:"created_at_ms"`
	ExcludedAt     int64   `json:"excluded_at_ms,omitempty"`
}

// UniqueKey 返回参数唯一键（参数编码 + 版本），用于幂等导入。
func (p *AtmosParameter) UniqueKey() string {
	return fmt.Sprintf("%s:%s", p.ParamCode, p.Version)
}

// EffectiveAt 判断参数在给定时刻是否处于有效期内（闭区间）。
func (p *AtmosParameter) EffectiveAt(ms int64) bool {
	return ms >= p.ValidFrom && ms <= p.ValidTo
}

// AllowTransition 校验参数状态流转。
func (p *AtmosParameter) AllowTransition(next string) error {
	allowed := map[string][]string{
		ParamRaw:             {ParamMatched, ParamExpired, ParamSpatialMismatch, ParamExcluded},
		ParamMatched:         {ParamExpired, ParamSpatialMismatch, ParamExcluded},
		ParamExpired:         {ParamExcluded},
		ParamSpatialMismatch: {ParamExcluded},
		ParamExcluded:        {},
	}
	ok := false
	for _, st := range allowed[p.Status] {
		if st == next {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("%w: parameter %s -> %s", ErrInvalidTransition, p.Status, next)
	}
	return nil
}

// ReflectivityUncertainty 返回参数对本条带表面反射率的敏感系数
// 与不确定度贡献的元组（用于传播计算）。
func (p *AtmosParameter) ReflectivityUncertainty() (sensitivity float64, unc float64) {
	switch p.ParamType {
	case ParamTypeAOD:
		return 0.18, p.AODUncertainty
	case ParamTypeWV:
		return 0.06, p.WVUncertainty
	case ParamTypeO3:
		return 0.01, p.AODUncertainty * 0.5
	default:
		return 0.004, 0.002
	}
}
