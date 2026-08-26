package service

import (
	"context"
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/matching"
	"task271-atmolineage/internal/model"
)

func TestProbeReplaceInvalidatesOldUncertainty(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	seed := seedTracedBatch(t, app, "UNC-1")
	edges, err := app.StripEdges(ctx, seed.x1.ID)
	if err != nil || len(edges) == 0 {
		t.Fatalf("edges: %v", err)
	}
	oldID := edges[0].ID
	v2, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "WV-UNC", ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v2",
		ValidFrom: 1_760_000_000_000 - 3_600_000, ValidTo: 1_760_000_000_000 + 86_400_000,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS: model.CRSEPSG4326, WVValue: 2.2, WVUncertainty: 0.02,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Matching.ReplaceEdge(ctx, matching.EdgeAction{
		EdgeID: oldID, ReplaceParamID: v2.ID,
	}, app.ParamsStore(), app.Now()); err != nil {
		t.Fatal(err)
	}
	rep, err := app.Propagate.ReportForStrip(ctx, seed.x1.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range rep.Items {
		if it.EdgeID == oldID {
			t.Fatalf("uncertainty still bound to replaced edge %s", oldID)
		}
	}
}
