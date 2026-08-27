package model

// 不确定性传播模型。
//
// 表面反射率总不确定度按线性误差传播公式合成：
//
//	u_total = sqrt( Σ_i (s_i * u_i)^2 )
//
// 其中 s_i 为参数 i 的敏感系数（∂ρ/∂p_i），u_i 为参数不确定度。
// 该模型假设各参数误差独立且小扰动线性，适用于大气校正参数
// 在正常观测范围内的近似。
const (
	// SensorNoiseUnc 是传感器随机噪声贡献的基准不确定度。
	SensorNoiseUnc = 0.005
	// ModelResidualUnc 是大气辐射传输模型残差贡献。
	ModelResidualUnc = 0.003
)

// UncertaintyItem 记录单条带内某一误差来源的传播贡献。
// 每个完整谱系边生成一条 UncertaintyItem；服务可按条带汇总
// 得到表面反射率总不确定度。
type UncertaintyItem struct {
	ID               string  `json:"id"`
	StripID          string  `json:"strip_id"`
	EdgeID           string  `json:"edge_id"`
	ParamType        string  `json:"param_type"`
	Sensitivity      float64 `json:"sensitivity"`
	ParamUncertainty float64 `json:"param_uncertainty"`
	Contribution     float64 `json:"contribution"` // = sensitivity * uncertainty
	CreatedAt        int64   `json:"created_at_ms"`
}

// TotalUncertainty 按平方和开根合成条带总不确定度。
// items 为空时退化为仅传感器噪声与模型残差的基准不确定度。
func TotalUncertainty(items []*UncertaintyItem) float64 {
	sum := SensorNoiseUnc*SensorNoiseUnc + ModelResidualUnc*ModelResidualUnc
	for _, it := range items {
		if it == nil {
			continue
		}
		sum += it.Contribution * it.Contribution
	}
	return sqrt(sum)
}

// Breakdown 返回按参数类型归类的贡献明细，用于自检与诊断。
type Breakdown struct {
	ParamType         string  `json:"param_type"`
	Count             int     `json:"count"`
	TotalContribution float64 `json:"total_contribution"`
}

// BreakDownByType 将误差项按参数类型聚合。
// 每次调用返回独立分配的切片，使各条带报告互不干扰——
// 早期实现复用包级 scratch 切片，导致后一条带的分解结果
// 覆盖前一条带报告的内存，两条报告共用一块底层数组。
func BreakDownByType(items []*UncertaintyItem) []Breakdown {
	by := map[string]*Breakdown{}
	order := []string{}
	for _, it := range items {
		if it == nil {
			continue
		}
		b, ok := by[it.ParamType]
		if !ok {
			b = &Breakdown{ParamType: it.ParamType}
			by[it.ParamType] = b
			order = append(order, it.ParamType)
		}
		b.Count++
		b.TotalContribution += it.Contribution
	}
	out := make([]Breakdown, 0, len(order))
	for _, t := range order {
		out = append(out, *by[t])
	}
	return out
}

// sqrt 使用牛顿迭代计算平方根，避免引入 math 包在全文件中的依赖噪音。
func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	guess := x
	for i := 0; i < 40; i++ {
		next := 0.5 * (guess + x/guess)
		if abs(next-guess) < 1e-12 {
			return next
		}
		guess = next
	}
	return guess
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
