package service

import (
	"context"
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

// TestIsolateClearsUncertaintyItems 验证隔离一条气溶胶参数后，
// 不确定度报告不再计入该参数的贡献，总值回落到基准。
// 回归点：此前边虽断裂，误差项仍残留，报告与总值不变。
func TestIsolateClearsUncertaintyItems(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	sb := seedTracedBatch(t, app, "ISO-001")

	// 隔离前：Y1（AOD 区）报告应恰好含一条 AOD 误差项。
	rep0, err := app.Propagate.ReportForStrip(ctx, sb.y1.ID)
	if err != nil {
		t.Fatalf("report before isolate: %v", err)
	}
	if len(rep0.Items) != 1 || rep0.Items[0].ParamType != model.ParamTypeAOD {
		t.Fatalf("Y1 items before isolate = %+v, want 1 AOD", rep0.Items)
	}
	total0 := rep0.Total

	// 隔离 AOD → 其边断裂，贡献应被清理。
	if _, err := app.IsolateWithLock(ctx, sb.aod.ID, "isolate aod"); err != nil {
		t.Fatalf("isolate: %v", err)
	}

	edgesY, err := app.StripEdges(ctx, sb.y1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(edgesY) != 1 || edgesY[0].Status != model.EdgeBroken {
		t.Fatalf("Y1 edge after isolate = %+v, want broken", edgesY)
	}

	rep1, err := app.Propagate.ReportForStrip(ctx, sb.y1.ID)
	if err != nil {
		t.Fatalf("report after isolate: %v", err)
	}
	if len(rep1.Items) != 0 {
		t.Fatalf("Y1 items after isolate = %+v, want 0 (stale contribution not cleaned)", rep1.Items)
	}
	// 总值应回落到仅含传感器噪声 + 模型残差的基准。
	baseline := model.TotalUncertainty(nil)
	if d := rep1.Total - baseline; d > 1e-12 || d < -1e-12 {
		t.Fatalf("Y1 total after isolate = %v, want baseline %v", rep1.Total, baseline)
	}
	if d := rep1.Total - total0; d > -1e-12 {
		t.Fatalf("total unchanged after isolate: before=%v after=%v (stale contribution still summed)", total0, rep1.Total)
	}

	// X1（WV 区）未受影响，其误差项与总值应保持不变。
	repX, err := app.Propagate.ReportForStrip(ctx, sb.x1.ID)
	if err != nil {
		t.Fatalf("X1 report: %v", err)
	}
	if len(repX.Items) != 1 || repX.Items[0].ParamType != model.ParamTypeWV {
		t.Fatalf("X1 items after isolate = %+v, want 1 WV (isolate must be edge-scoped)", repX.Items)
	}
}

