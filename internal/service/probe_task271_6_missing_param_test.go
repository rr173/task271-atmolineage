package service

import (
	"context"
	"errors"
	"testing"

	"task271-atmolineage/internal/model"
)

func TestProbePropagateMissingParamReturnsError(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	seed := seedTracedBatch(t, app, "NIL-1")
	db := app.DB().SQL()
	if _, err := db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM atmos_parameters WHERE id = ?", seed.wv.ID); err != nil {
		t.Fatalf("delete param: %v", err)
	}
	_, err := app.Propagate.PropagateStrip(ctx, seed.x1.ID)
	if err == nil {
		t.Fatal("propagate with missing parameter must return error, not succeed or panic")
	}
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
