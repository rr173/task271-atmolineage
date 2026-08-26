package model

import "testing"

func TestBBoxIntersects(t *testing.T) {
	a := BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30}
	overlapping := BBox{MinLon: 111, MaxLon: 113, MinLat: 29, MaxLat: 31}
	disjoint := BBox{MinLon: 114, MaxLon: 116, MinLat: 32, MaxLat: 34}
	adjacent := BBox{MinLon: 112, MaxLon: 114, MinLat: 28, MaxLat: 30}

	if !a.Intersects(overlapping) {
		t.Error("overlapping bboxes must intersect")
	}
	if a.Intersects(disjoint) {
		t.Error("disjoint bboxes must not intersect")
	}
	if a.Intersects(adjacent) {
		t.Error("adjacent (edge-touching) bboxes must not intersect per half-open semantics")
	}
}

func TestBBoxOverlapRatio(t *testing.T) {
	a := BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30} // 4 单位面积
	full := BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30}
	half := BBox{MinLon: 110, MaxLon: 111, MinLat: 28, MaxLat: 30} // 2 单位面积

	if r := a.OverlapRatio(full); r != 1.0 {
		t.Errorf("full overlap ratio = %v, want 1.0", r)
	}
	if r := a.OverlapRatio(half); r != 0.5 {
		t.Errorf("half overlap ratio = %v, want 0.5", r)
	}
	if r := a.OverlapRatio(BBox{MinLon: 200, MaxLon: 210, MinLat: 0, MaxLat: 5}); r != 0.0 {
		t.Errorf("disjoint overlap ratio = %v, want 0.0", r)
	}
}

func TestCRSWhiteList(t *testing.T) {
	if !IsKnownCRS(CRSEPSG4326) {
		t.Error("EPSG:4326 must be known")
	}
	if IsKnownCRS("EPSG:9999") {
		t.Error("unknown CRS must be rejected")
	}
	if IsKnownCRS("") {
		t.Error("empty CRS must be rejected")
	}
}

func TestParameterEffectiveAt(t *testing.T) {
	p := &AtmosParameter{ValidFrom: 1000, ValidTo: 2000}
	if !p.EffectiveAt(1000) || !p.EffectiveAt(2000) || !p.EffectiveAt(1500) {
		t.Error("in-range times must be effective (closed interval)")
	}
	if p.EffectiveAt(999) || p.EffectiveAt(2001) {
		t.Error("out-of-range times must not be effective")
	}
}

func TestTotalUncertainty(t *testing.T) {
	items := []*UncertaintyItem{
		{ParamType: ParamTypeAOD, Sensitivity: 0.18, ParamUncertainty: 0.05, Contribution: 0.009},
		{ParamType: ParamTypeWV, Sensitivity: 0.06, ParamUncertainty: 0.02, Contribution: 0.0012},
	}
	total := TotalUncertainty(items)
	// sqrt(0.009^2 + 0.0012^2 + 0.005^2 + 0.003^2)
	expected := sqrt(0.009*0.009 + 0.0012*0.0012 + SensorNoiseUnc*SensorNoiseUnc + ModelResidualUnc*ModelResidualUnc)
	if abs(total-expected) > 1e-12 {
		t.Errorf("total = %v, want %v", total, expected)
	}
}

func TestTotalUncertaintyEmpty(t *testing.T) {
	total := TotalUncertainty(nil)
	expected := sqrt(SensorNoiseUnc*SensorNoiseUnc + ModelResidualUnc*ModelResidualUnc)
	if abs(total-expected) > 1e-12 {
		t.Errorf("baseline total = %v, want %v", total, expected)
	}
}
