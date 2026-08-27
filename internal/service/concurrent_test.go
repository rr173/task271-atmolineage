package service

import (
	"context"
	"sync"
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/product"
)

// TestConcurrentTraceBatchLineageMerge 校验并发追溯时的谱系合并：
// 同一批次上多个追溯请求并行时，每条带最终只能有一条活动
// 谱系边，且不确定度不得重复累加。修复前批次锁失效，并发请求
// 各自选中不同参数留下多条 complete 边，并抛 UNIQUE 冲突错误。
func TestConcurrentTraceBatchLineageMerge(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	now := int64(1_760_000_000_000)

	batch, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code: "CONC-001", Sensor: "SENTINEL-2", Region: "test",
		BBox:      model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: now - 86_400_000, EndTime: now + 86_400_000, CRS: model.CRSEPSG4326,
	})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}

	// 两条条带，分别覆盖 X、Y 子区域。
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

	// X 区与 Y 区各一个参数，覆盖区不重叠 → 各自只有一个候选，
	// 消除“最佳参数选择分歧”这一变量，专注谱系合并并发。
	if _, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "WV-X", ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v1",
		ValidFrom: now - 3_600_000, ValidTo: now + 86_400_000,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS: model.CRSEPSG4326, WVValue: 2.1, WVUncertainty: 0.02,
	}); err != nil {
		t.Fatalf("import WV-X: %v", err)
	}
	if _, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "AOD-Y", ParamType: model.ParamTypeAOD, SourceProduct: "MERRA2", Version: "v1",
		ValidFrom: now - 86_400_000, ValidTo: now + 86_400_000,
		BBox: model.BBox{MinLon: 114, MaxLon: 116, MinLat: 32, MaxLat: 34},
		CRS: model.CRSEPSG4326, AODValue: 0.35, AODUncertainty: 0.05,
	}); err != nil {
		t.Fatalf("import AOD-Y: %v", err)
	}

	if _, err := app.Batches.BeginTrace(ctx, batch.ID); err != nil {
		t.Fatalf("begin trace: %v", err)
	}

	// 并发发起 8 个完整追溯请求。修复前会出现：
	//  - 部分 TraceBatch 直接报错（UNIQUE 冲突或 sqlite locked）；
	//  - 部分条带留下多条 complete 边；
	//  - 不确定度重复累加。
	const N = 8
	var wg sync.WaitGroup
	errs := make([]error, N)
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func(i int) {
			defer wg.Done()
			_, _, errs[i] = app.TraceBatch(ctx, batch.ID)
		}(i)
	}
	wg.Wait()

	// 1. 不允许有任何请求直接报错（修复前“有时直接报错”）。
	for i, e := range errs {
		if e != nil {
			t.Errorf("concurrent TraceBatch[%d] error: %v", i, e)
		}
	}

	// 2. 每条带只允许一条活动谱系边。
	for _, st := range []*struct {
		id    string
		label string
	}{{x1.ID, "X1"}, {y1.ID, "Y1"}} {
		edges, err := app.StripEdges(ctx, st.id)
		if err != nil {
			t.Fatalf("list %s edges: %v", st.label, err)
		}
		active := 0
		for _, e := range edges {
			if e.IsActive() {
				active++
			}
		}
		if active != 1 {
			t.Errorf("strip %s has %d active edges, want 1 (edges=%+v)", st.label, active, edges)
		}
	}

	// 3. 每条带不确定度项数等于其活动边数，且非零。
	for _, st := range []struct {
		id    string
		label string
	}{{x1.ID, "X1"}, {y1.ID, "Y1"}} {
		rep, err := app.Propagate.ReportForStrip(ctx, st.id)
		if err != nil {
			t.Fatalf("report %s: %v", st.label, err)
		}
		if len(rep.Items) != 1 {
			t.Errorf("strip %s uncertainty items = %d, want 1 (total=%.5f)", st.label, len(rep.Items), rep.Total)
		}
	}
}

// TestConcurrentSingleStripMatchIdempotent 校验单条带匹配端点
// （POST /api/strips/{id}/match，不经过批次锁）并发时不会因
// UNIQUE 冲突直接报错，而是幂等复用同一条边。
func TestConcurrentSingleStripMatchIdempotent(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	now := int64(1_760_000_000_000)

	batch, err := app.Batches.CreateBatch(ctx, product.BatchInput{
		Code: "CONC-002", Sensor: "SENTINEL-2", Region: "test",
		BBox:      model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: now - 86_400_000, EndTime: now + 86_400_000, CRS: model.CRSEPSG4326,
	})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	st, _, err := app.Batches.ImportStrip(ctx, product.StripInput{
		BatchID: batch.ID, StripCode: "S1", Sensor: "SENTINEL-2", OrbitNo: 1,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		AcquiredAt: now - 1_800_000, CRS: model.CRSEPSG4326, CloudCoverPct: 2,
	})
	if err != nil {
		t.Fatalf("import strip: %v", err)
	}
	if _, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: "WV", ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v1",
		ValidFrom: now - 3_600_000, ValidTo: now + 86_400_000,
		BBox: model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30},
		CRS: model.CRSEPSG4326, WVValue: 2.1, WVUncertainty: 0.02,
	}); err != nil {
		t.Fatalf("import param: %v", err)
	}

	const N = 8
	var wg sync.WaitGroup
	errs := make([]error, N)
	wg.Add(N)
	for i := 0; i < N; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = app.Matching.MatchStrip(ctx, st.ID, now)
		}(i)
	}
	wg.Wait()

	for i, e := range errs {
		if e != nil {
			t.Errorf("concurrent MatchStrip[%d] error: %v", i, e)
		}
	}
	edges, err := app.StripEdges(ctx, st.ID)
	if err != nil {
		t.Fatalf("list edges: %v", err)
	}
	active := 0
	for _, e := range edges {
		if e.IsActive() {
			active++
		}
	}
	if active != 1 {
		t.Errorf("strip has %d active edges, want 1 (edges=%+v)", active, edges)
	}
}

// TestBatchLockSerializesSameBatch 验证批次锁语义：同一批次
// 的锁请求串行执行，不同批次可并行。回归保护修复后的锁实现。
func TestBatchLockSerializesSameBatch(t *testing.T) {
	l := newBatchLocker()
	const workers = 5
	var inFlight, maxInFlight int
	var mu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			unlock := l.lock("batch-A")
			defer unlock()
			mu.Lock()
			inFlight++
			if inFlight > maxInFlight {
				maxInFlight = inFlight
			}
			mu.Unlock()
			// 模拟一次批次写流程耗时。
			ch := make(chan struct{})
			close(ch)
			<-ch
			mu.Lock()
			inFlight--
			mu.Unlock()
		}()
	}
	wg.Wait()
	if maxInFlight != 1 {
		t.Errorf("same-batch maxInFlight = %d, want 1", maxInFlight)
	}
}

// TestBatchLockDoesNotBlockDifferentBatches 验证不同批次互不阻塞。
func TestBatchLockDoesNotBlockDifferentBatches(t *testing.T) {
	l := newBatchLocker()
	done := make(chan struct{})
	// 持有 batch-1 的锁，但不释放。
	unlock1 := l.lock("batch-1")
	defer unlock1()

	started := make(chan struct{})
	go func() {
		close(started)
		unlock2 := l.lock("batch-2")
		defer unlock2()
		close(done)
	}()
	<-started
	// 不同批次应能立即获得锁；若阻塞则测试超时失败。
	<-done
}
