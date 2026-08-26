package service

import (
	"context"
	"testing"
)

func TestProbeIsolateClearsStaleUncertainty(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	seed := seedTracedBatch(t, app, "ISO-1")
	before, err := app.Propagate.ReportForStrip(ctx, seed.y1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Items) == 0 {
		t.Fatal("expected uncertainty items before isolate")
	}
	if _, err := app.IsolateWithLock(ctx, seed.aod.ID, "bad aod"); err != nil {
		t.Fatal(err)
	}
	after, err := app.Propagate.ReportForStrip(ctx, seed.y1.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range after.Items {
		t.Fatalf("stale uncertainty remains after isolate: %+v", it)
	}
}
