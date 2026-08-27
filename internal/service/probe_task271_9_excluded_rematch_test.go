package service

import (
	"context"
	"testing"

	"task271-atmolineage/internal/model"
)

func TestProbeRetraceDoesNotResurrectExcludedParam(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	seed := seedTracedBatch(t, app, "EXCL-1")
	if _, err := app.IsolateWithLock(ctx, seed.aod.ID, "qa reject"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := app.TraceBatch(ctx, seed.batch.ID); err != nil {
		t.Fatal(err)
	}
	edges, err := app.StripEdges(ctx, seed.y1.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range edges {
		if e.ParamID == seed.aod.ID && e.Status == model.EdgeComplete {
			t.Fatalf("excluded parameter resurrected as complete edge: %+v", e)
		}
	}
	p, err := app.Atmos.GetParameter(ctx, seed.aod.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != model.ParamExcluded {
		t.Fatalf("param status = %s, want excluded", p.Status)
	}
}
