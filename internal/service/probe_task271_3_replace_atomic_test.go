package service

import (
	"context"
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/matching"
	"task271-atmolineage/internal/model"
)

func TestProbeReplaceDoesNotLeaveOrphanLineage(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	seed := seedTracedBatch(t, app, "REPL-1")
	hist, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "WV-HIST", ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "hist",
		ValidFrom: 1_760_000_000_000 - 3_600_000, ValidTo: 1_760_000_000_000 + 86_400_000,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS: model.CRSEPSG4326, WVValue: 2.0, WVUncertainty: 0.02,
	})
	if err != nil {
		t.Fatal(err)
	}
	edges, err := app.StripEdges(ctx, seed.x1.ID)
	if err != nil || len(edges) == 0 {
		t.Fatalf("edges: %v", err)
	}
	old := edges[0]
	_, err = app.DB().SQL().Exec(
		`INSERT INTO lineage_edges (id, strip_id, param_id, match_kind, match_score, status, created_at, confirmed_at, replaced_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 0, '')`,
		"hist-edge", seed.x1.ID, hist.ID, model.MatchReplacement, 0.5, model.EdgeBroken, int64(1),
	)
	if err != nil {
		t.Fatalf("insert historical edge: %v", err)
	}
	_, err = app.Matching.ReplaceEdge(ctx, matching.EdgeAction{
		EdgeID: old.ID, ReplaceParamID: hist.ID,
	}, app.ParamsStore(), app.Now())
	after, aerr := app.StripEdges(ctx, seed.x1.ID)
	if aerr != nil {
		t.Fatal(aerr)
	}
	active := 0
	for _, e := range after {
		if e.IsActive() {
			active++
		}
	}
	if err != nil {
		if active == 0 {
			t.Fatalf("failed replace left no active edge (partial persist): err=%v edges=%+v", err, after)
		}
		return
	}
	if active != 1 {
		t.Fatalf("successful replace active=%d, want 1", active)
	}
}
