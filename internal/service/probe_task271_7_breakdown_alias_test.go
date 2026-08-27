package service

import (
	"testing"

	"task271-atmolineage/internal/model"
)

func TestProbeBreakdownDoesNotAliasScratch(t *testing.T) {
	first := model.BreakDownByType([]*model.UncertaintyItem{
		{ParamType: model.ParamTypeAOD, Contribution: 0.01},
	})
	second := model.BreakDownByType([]*model.UncertaintyItem{
		{ParamType: model.ParamTypeWV, Contribution: 0.02},
	})
	if len(first) != 1 || first[0].ParamType != model.ParamTypeAOD {
		t.Fatalf("first breakdown mutated after second call: %+v", first)
	}
	if len(second) != 1 || second[0].ParamType != model.ParamTypeWV {
		t.Fatalf("second breakdown = %+v", second)
	}
}
