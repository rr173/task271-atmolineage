package matching

import (
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/model"
)

func TestScorePreference(t *testing.T) {
	at := int64(1000)
	base := &atmos.Judgment{
		Param: &model.AtmosParameter{ValidFrom: 0, ValidTo: 2000},
	}
	// 空间重叠高但剩余时效短的参数，应优于空间重叠低但时效长的参数？
	// 权重：空间 0.7，时效 0.3。
	highSpatial := &atmos.Judgment{Param: &model.AtmosParameter{ValidFrom: 500, ValidTo: 1500}}
	scoreHigh := Score(highSpatial, at, 1.0)
	// temporal = (1500-1000)/1000 = 0.5 → 0.7*1 + 0.3*0.5 = 0.85
	if abs(scoreHigh-0.85) > 1e-9 {
		t.Errorf("scoreHigh = %v, want 0.85", scoreHigh)
	}

	lowSpatial := &atmos.Judgment{Param: &model.AtmosParameter{ValidFrom: 0, ValidTo: 2000}}
	scoreLow := Score(lowSpatial, at, 0.5)
	// temporal = (2000-1000)/2000 = 0.5 → 0.7*0.5 + 0.3*0.5 = 0.5
	if abs(scoreLow-0.5) > 1e-9 {
		t.Errorf("scoreLow = %v, want 0.5", scoreLow)
	}
	_ = base
}

func TestScoreTemporalCap(t *testing.T) {
	// 参数在很久以后过期：时效余量按 1 封顶。
	j := &atmos.Judgment{Param: &model.AtmosParameter{ValidFrom: 0, ValidTo: 1_000_000}}
	score := Score(j, 1000, 1.0)
	if score > 1.0 {
		t.Errorf("score must be capped at 1.0, got %v", score)
	}
	// 剩余有效期比例 = 999000/1000000 ≈ 0.999 → 0.7 + 0.3*0.999 ≈ 0.9997
	if score < 0.99 {
		t.Errorf("score should be near 1.0, got %v", score)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
