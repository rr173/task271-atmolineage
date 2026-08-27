package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/product"
)

func TestProbeConcurrentTraceIdempotent(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	now := int64(1_760_000_000_000)
	batch, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code: "CONC-1", Sensor: "SENTINEL-2", Region: "r",
		BBox: model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: now - 86_400_000, EndTime: now + 86_400_000, CRS: model.CRSEPSG4326,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := app.Batches.ImportStrip(ctx, product.StripInput{
		BatchID: batch.ID, StripCode: "X1", Sensor: "SENTINEL-2", OrbitNo: 1,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		AcquiredAt: now - 1_800_000, CRS: model.CRSEPSG4326,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "WV-C", ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v1",
		ValidFrom: now - 3_600_000, ValidTo: now + 86_400_000,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS: model.CRSEPSG4326, WVValue: 2.1, WVUncertainty: 0.02,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Batches.BeginTrace(ctx, batch.ID); err != nil {
		t.Fatal(err)
	}
	var fail atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, _, err := app.TraceBatch(ctx, batch.ID); err != nil {
				fail.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if fail.Load() != 0 {
		t.Fatalf("concurrent trace errors = %d, want 0 (idempotent under batch lock)", fail.Load())
	}
	strips, err := app.Batches.ListStrips(ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	edges, err := app.StripEdges(ctx, strips[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	complete := 0
	for _, e := range edges {
		if e.IsActive() {
			complete++
		}
	}
	if complete != 1 {
		t.Fatalf("active edges = %d, want 1", complete)
	}
}
