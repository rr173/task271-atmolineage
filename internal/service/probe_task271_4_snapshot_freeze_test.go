package service

import (
	"context"
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/lineage"
	"task271-atmolineage/internal/matching"
	"task271-atmolineage/internal/model"
)

func TestProbePublishedSnapshotIgnoresLaterReplace(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	seed := seedTracedBatch(t, app, "SNAP-1")
	draft, err := app.Lineage.CreateDraft(ctx, lineage.SnapshotInput{BatchID: seed.batch.ID, Label: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := app.Lineage.Publish(ctx, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	frozenBefore, err := app.Lineage.FrozenEdges(ctx, pub.ID)
	if err != nil {
		t.Fatal(err)
	}
	var x1Ver string
	for _, e := range frozenBefore {
		if e.StripCode == "X1" {
			x1Ver = e.ParamVersion
		}
	}
	if x1Ver == "" {
		t.Fatal("missing X1 frozen edge")
	}
	v2, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "WV-SNAP", ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v2",
		ValidFrom: 1_760_000_000_000 - 3_600_000, ValidTo: 1_760_000_000_000 + 86_400_000,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS: model.CRSEPSG4326, WVValue: 2.2, WVUncertainty: 0.02,
	})
	if err != nil {
		t.Fatal(err)
	}
	edges, err := app.StripEdges(ctx, seed.x1.ID)
	if err != nil {
		t.Fatal(err)
	}
	var live *model.LineageEdge
	for _, e := range edges {
		if e.IsActive() {
			live = e
		}
	}
	if live == nil {
		t.Fatal("no active edge")
	}
	if _, err := app.Matching.ReplaceEdge(ctx, matching.EdgeAction{
		EdgeID: live.ID, ReplaceParamID: v2.ID,
	}, app.ParamsStore(), app.Now()); err != nil {
		t.Fatal(err)
	}
	frozenAfter, err := app.Lineage.FrozenEdges(ctx, pub.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range frozenAfter {
		if e.StripCode == "X1" && e.ParamVersion != x1Ver {
			t.Fatalf("published snapshot mutated: X1 version %s -> %s", x1Ver, e.ParamVersion)
		}
	}
	trace, err := app.Lineage.TraceStrip(ctx, pub.ID, "X1")
	if err != nil {
		t.Fatal(err)
	}
	if len(trace) == 0 || trace[0].ParamVersion != x1Ver {
		t.Fatalf("trace after replace = %+v, want version %s", trace, x1Ver)
	}
}
