package service

import (
	"context"
	"errors"
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/product"
)

func TestProbeTraceHonorsCancel(t *testing.T) {
	app, _ := newTestApp(t)
	now := int64(1_760_000_000_000)
	ctx := context.Background()
	batch, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code: "CTX-1", Sensor: "SENTINEL-2", Region: "r",
		BBox: model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: now - 86_400_000, EndTime: now + 86_400_000, CRS: model.CRSEPSG4326,
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, code := range []string{"A", "B", "C", "D"} {
		bbox := model.BBox{MinLon: 110 + float64(i), MaxLon: 111 + float64(i), MinLat: 28, MaxLat: 30}
		if _, _, err := app.Batches.ImportStrip(ctx, product.StripInput{
			BatchID: batch.ID, StripCode: code, Sensor: "SENTINEL-2", OrbitNo: i + 1,
			BBox: bbox, AcquiredAt: now - 1_800_000, CRS: model.CRSEPSG4326,
		}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
			ParamCode: "P-" + code, ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v1",
			ValidFrom: now - 3_600_000, ValidTo: now + 86_400_000, BBox: bbox,
			CRS: model.CRSEPSG4326, WVValue: 2.1, WVUncertainty: 0.02,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := app.Batches.BeginTrace(ctx, batch.ID); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	matched, _, err := app.TraceBatch(canceled, batch.ID)
	if err == nil {
		t.Fatal("cancelled trace must return error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if matched != 0 {
		t.Fatalf("matched = %d after cancel, want 0", matched)
	}
}
