package propagate

import (
	"testing"

	"task271-atmolineage/internal/model"
)

func TestLinearPropagatorBuildAndTotal(t *testing.T) {
	lp := NewLinearPropagator()
	params := []*model.AtmosParameter{
		{ParamType: model.ParamTypeAOD, AODUncertainty: 0.05},
		{ParamType: model.ParamTypeWV, WVUncertainty: 0.02},
	}
	items := lp.BuildItems(params)
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	// AOD: s=0.18, u=0.05 → c=0.009；WV: s=0.06, u=0.02 → c=0.0012
	if items[0].Contribution != 0.009 {
		t.Errorf("AOD contribution = %v, want 0.009", items[0].Contribution)
	}
	if items[1].Contribution != 0.0012 {
		t.Errorf("WV contribution = %v, want 0.0012", items[1].Contribution)
	}
	total := lp.Total(items)
	expected := 0.009*0.009 + 0.0012*0.0012 + model.SensorNoiseUnc*model.SensorNoiseUnc + model.ModelResidualUnc*model.ModelResidualUnc
	// 用简单比较：平方和与期望平方和的差应小于 1e-12
	if diff := total*total - expected; diff > 1e-12 || diff < -1e-12 {
		t.Errorf("total^2 = %v, want %v", total*total, expected)
	}
}

func TestLinearPropagatorBreakdown(t *testing.T) {
	lp := NewLinearPropagator()
	items := []Item{
		{ParamType: "aod", Contribution: 0.009},
		{ParamType: "aod", Contribution: 0.005},
		{ParamType: "wv", Contribution: 0.0012},
	}
	bk := lp.Breakdown(items)
	if len(bk) != 2 {
		t.Fatalf("breakdown groups = %d, want 2", len(bk))
	}
	byType := map[string]model.Breakdown{}
	for _, b := range bk {
		byType[b.ParamType] = b
	}
	if a := byType["aod"]; a.Count != 2 || abs(a.TotalContribution-0.014) > 1e-9 {
		t.Errorf("aod breakdown = %+v", a)
	}
	if w := byType["wv"]; w.Count != 1 || abs(w.TotalContribution-0.0012) > 1e-9 {
		t.Errorf("wv breakdown = %+v", w)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func TestSensitivityPerType(t *testing.T) {
	cases := []struct {
		typ string
		s   float64
	}{
		{model.ParamTypeAOD, 0.18},
		{model.ParamTypeWV, 0.06},
		{model.ParamTypeO3, 0.01},
		{model.ParamTypeRay, 0.004},
	}
	for _, c := range cases {
		p := &model.AtmosParameter{ParamType: c.typ, AODUncertainty: 1.0, WVUncertainty: 1.0}
		s, _ := p.ReflectivityUncertainty()
		if s != c.s {
			t.Errorf("sensitivity(%s) = %v, want %v", c.typ, s, c.s)
		}
	}
}
