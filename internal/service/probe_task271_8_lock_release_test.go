package service

import (
	"context"
	"testing"
	"time"
)

func TestProbeCancelledTraceReleasesBatchLock(t *testing.T) {
	app, _ := newTestApp(t)
	seed := seedTracedBatch(t, app, "DEFER-1")
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := app.TraceBatch(canceled, seed.batch.ID)
	if err == nil {
		t.Fatal("cancelled trace must return error")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = app.TraceBatch(context.Background(), seed.batch.ID)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("batch lock leaked after cancelled trace; subsequent trace blocked")
	}
}
