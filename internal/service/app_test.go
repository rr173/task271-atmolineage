package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/product"
	"task271-atmolineage/internal/store"
)

// newTestApp 创建临时库上的应用实例，并固定时间源。
func newTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	now := int64(1_760_000_000_000)
	store.SetTimeNow(func() int64 { return now })

	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		db.Close()
		store.SetTimeNow(nil)
	})
	return New(db), dbPath
}

func TestEndToEndLineageFlow(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	now := int64(1_760_000_000_000)

	// 1. 创建批次
	batch, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code:      "E2E-001",
		Sensor:    "SENTINEL-2",
		Region:    "test",
		BBox:      model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: now - 86_400_000,
		EndTime:   now + 86_400_000,
		CRS:       model.CRSEPSG4326,
	})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}

	// 2. 导入两条条带
	x1, _, err := app.Batches.ImportStrip(ctx, product.StripInput{
		BatchID:       batch.ID,
		StripCode:     "X1",
		Sensor:        "SENTINEL-2",
		OrbitNo:       1,
		BBox:          model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		AcquiredAt:    now - 1_800_000,
		CRS:           model.CRSEPSG4326,
		CloudCoverPct: 2,
	})
	if err != nil {
		t.Fatalf("import strip X1: %v", err)
	}
	if _, _, err := app.Batches.ImportStrip(ctx, product.StripInput{
		BatchID:       batch.ID,
		StripCode:     "Y1",
		Sensor:        "SENTINEL-2",
		OrbitNo:       1,
		BBox:          model.BBox{MinLon: 114, MaxLon: 116, MinLat: 32, MaxLat: 34},
		AcquiredAt:    now - 1_800_000,
		CRS:           model.CRSEPSG4326,
		CloudCoverPct: 2,
	}); err != nil {
		t.Fatalf("import strip Y1: %v", err)
	}

	// 3. 导入参数：X 区水汽（将过期）+ Y 区气溶胶
	if _, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode:     "WV",
		ParamType:     model.ParamTypeWV,
		SourceProduct: "GFS",
		Version:       "v1",
		ValidFrom:     now - 3_600_000,
		ValidTo:       now + 3_600_000,
		BBox:          model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS:           model.CRSEPSG4326,
		WVValue:       2.1,
		WVUncertainty: 0.02,
	}); err != nil {
		t.Fatalf("import WV: %v", err)
	}
	paod, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode:      "AOD",
		ParamType:      model.ParamTypeAOD,
		SourceProduct:  "MERRA2",
		Version:        "v1",
		ValidFrom:      now - 86_400_000,
		ValidTo:        now + 86_400_000,
		BBox:           model.BBox{MinLon: 114, MaxLon: 116, MinLat: 32, MaxLat: 34},
		CRS:            model.CRSEPSG4326,
		AODValue:       0.35,
		AODUncertainty: 0.05,
	})
	if err != nil {
		t.Fatalf("import AOD: %v", err)
	}

	// 4. 追溯
	if _, err := app.Batches.BeginTrace(ctx, batch.ID); err != nil {
		t.Fatalf("begin trace: %v", err)
	}
	matched, propagated, err := app.TraceBatch(ctx, batch.ID)
	if err != nil {
		t.Fatalf("trace batch: %v", err)
	}
	if matched != 2 || propagated != 2 {
		t.Fatalf("trace counts = %d/%d, want 2/2", matched, propagated)
	}

	// 5. X1 应匹配到 WV（仅该参数覆盖 X 区）
	edgesX, err := app.StripEdges(ctx, x1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(edgesX) != 1 || edgesX[0].Status != model.EdgeComplete {
		t.Fatalf("X1 edges = %+v", edgesX)
	}

	// 6. 时间推进 → WV 过期 → 边断裂
	store.SetTimeNow(func() int64 { return now + 7_200_000 })
	if _, _, err := app.TraceBatch(ctx, batch.ID); err != nil {
		t.Fatalf("re-trace: %v", err)
	}
	edgesX2, err := app.StripEdges(ctx, x1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if edgesX2[0].Status != model.EdgeBroken {
		t.Fatalf("expected broken edge after expiry, got %+v", edgesX2[0])
	}

	// 7. 隔离 AOD 参数 → 其边断裂
	affected, err := app.IsolateWithLock(ctx, paod.ID, "test isolate")
	if err != nil {
		t.Fatalf("isolate: %v", err)
	}
	if affected != 1 {
		t.Fatalf("affected strips = %d, want 1", affected)
	}

	// 8. 自检：存在断裂边时 OK=false
	rep, err := app.SelfCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK {
		t.Error("selfcheck must be false with broken edges and no snapshot")
	}
}

// TestTraceBatchCancelStopsPipeline 回归：客户端断开（ctx 取消）后，
// 追溯流水线必须立即中止，已取消则不再落库任何条带——
// 其余条带不得继续写进谱系（取消传播生效）。
func TestTraceBatchCancelStopsPipeline(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	now := int64(1_760_000_000_000)

	// 批次 + 两条带（覆盖同一子区域，便于都能命中同一参数）。
	batch, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code: "CANCEL-001", Sensor: "SENTINEL-2", Region: "test",
		BBox:      model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: now - 86_400_000, EndTime: now + 86_400_000, CRS: model.CRSEPSG4326,
	})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	for _, code := range []string{"C1", "C2"} {
		if _, _, err := app.Batches.ImportStrip(ctx, product.StripInput{
			BatchID: batch.ID, StripCode: code, Sensor: "SENTINEL-2", OrbitNo: 1,
			BBox:       model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
			AcquiredAt: now - 1_800_000, CRS: model.CRSEPSG4326, CloudCoverPct: 2,
		}); err != nil {
			t.Fatalf("import strip %s: %v", code, err)
		}
	}
	// 两条带都能命中的水汽参数。
	if _, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "WV-CANCEL", ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v1",
		ValidFrom: now - 3_600_000, ValidTo: now + 86_400_000,
		BBox:      model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS:       model.CRSEPSG4326, WVValue: 2.1, WVUncertainty: 0.02,
	}); err != nil {
		t.Fatalf("import WV: %v", err)
	}
	if _, err := app.Batches.BeginTrace(ctx, batch.ID); err != nil {
		t.Fatalf("begin trace: %v", err)
	}

	// 客户端断开：取消 ctx 后再追溯，应立即返回 context.Canceled，
	// 且不落库任何条带（无谱系边、无误差项、条带仍为 imported）。
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	matched, propagated, err := app.TraceBatch(cancelCtx, batch.ID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("trace with cancelled ctx: err = %v, want context.Canceled", err)
	}
	if matched != 0 || propagated != 0 {
		t.Fatalf("trace counts = %d/%d, want 0/0 after cancel", matched, propagated)
	}

	strips, err := app.strips.ListStripsByBatch(batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range strips {
		if st.Status != model.StripImported {
			t.Fatalf("strip %s status = %s, want imported (not persisted)", st.StripCode, st.Status)
		}
	}
	// 全库无谱系边、无误差项：断开后未继续落库。
	edges, err := app.edges.ListAllEdges()
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 0 {
		t.Fatalf("expected no lineage edges after cancel, got %d", len(edges))
	}

	// 用未取消的 ctx 重跑可正常追溯，证明取消只是中止而非破坏状态。
	if _, _, err := app.TraceBatch(ctx, batch.ID); err != nil {
		t.Fatalf("trace after re-run: %v", err)
	}
}

func TestRejectInvalidInputs(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)

	// CRS 不明
	if _, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code:   "B1",
		Sensor: "S1",
		CRS:    "",
	}); err == nil {
		t.Error("empty CRS must be rejected")
	}
	// 时间倒置
	if _, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code:      "B2",
		Sensor:    "S1",
		CRS:       model.CRSEPSG4326,
		StartTime: 2000,
		EndTime:   1000,
	}); err == nil {
		t.Error("inverted time range must be rejected")
	}
	// 空间倒置
	if _, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code:   "B3",
		Sensor: "S1",
		CRS:    model.CRSEPSG4326,
		BBox:   model.BBox{MinLon: 116, MaxLon: 110, MinLat: 28, MaxLat: 34},
	}); err == nil {
		t.Error("inverted spatial range must be rejected")
	}
}

type seededBatch struct {
	batch *model.ProductBatch
	x1    *model.ImageStrip
	y1    *model.ImageStrip
	wv    *model.AtmosParameter
	aod   *model.AtmosParameter
}

func seedTracedBatch(t *testing.T, app *App, code string) seededBatch {
	t.Helper()
	ctx := context.Background()
	now := int64(1_760_000_000_000)
	batch, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code: code, Sensor: "SENTINEL-2", Region: "probe",
		BBox:      model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: now - 86_400_000, EndTime: now + 86_400_000, CRS: model.CRSEPSG4326,
	})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	x1, _, err := app.Batches.ImportStrip(ctx, product.StripInput{
		BatchID: batch.ID, StripCode: "X1", Sensor: "SENTINEL-2", OrbitNo: 1,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		AcquiredAt: now - 1_800_000, CRS: model.CRSEPSG4326, CloudCoverPct: 2,
	})
	if err != nil {
		t.Fatalf("import X1: %v", err)
	}
	y1, _, err := app.Batches.ImportStrip(ctx, product.StripInput{
		BatchID: batch.ID, StripCode: "Y1", Sensor: "SENTINEL-2", OrbitNo: 1,
		BBox: model.BBox{MinLon: 114, MaxLon: 116, MinLat: 32, MaxLat: 34},
		AcquiredAt: now - 1_800_000, CRS: model.CRSEPSG4326, CloudCoverPct: 2,
	})
	if err != nil {
		t.Fatalf("import Y1: %v", err)
	}
	wv, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "WV-" + code, ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v1",
		ValidFrom: now - 3_600_000, ValidTo: now + 86_400_000,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS: model.CRSEPSG4326, WVValue: 2.1, WVUncertainty: 0.02,
	})
	if err != nil {
		t.Fatalf("import WV: %v", err)
	}
	aod, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "AOD-" + code, ParamType: model.ParamTypeAOD, SourceProduct: "MERRA2", Version: "v1",
		ValidFrom: now - 86_400_000, ValidTo: now + 86_400_000,
		BBox: model.BBox{MinLon: 114, MaxLon: 116, MinLat: 32, MaxLat: 34},
		CRS: model.CRSEPSG4326, AODValue: 0.35, AODUncertainty: 0.05,
	})
	if err != nil {
		t.Fatalf("import AOD: %v", err)
	}
	if _, err := app.Batches.BeginTrace(ctx, batch.ID); err != nil {
		t.Fatalf("begin trace: %v", err)
	}
	if _, _, err := app.TraceBatch(ctx, batch.ID); err != nil {
		t.Fatalf("trace: %v", err)
	}
	return seededBatch{batch: batch, x1: x1, y1: y1, wv: wv, aod: aod}
}

