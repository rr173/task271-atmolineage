package service

import (
	"context"
	"testing"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/lineage"
	"task271-atmolineage/internal/matching"
	"task271-atmolineage/internal/model"
)

// TestPublishedSnapshotIsolatedFromLiveLineage 验证已发布快照与实时谱系隔离：
// 快照发布后即使更换水汽参数版本（实时边指向新参数），快照内追溯出的
// 条带谱系仍冻结在发布时刻的参数版本上，不随实时谱系漂移。
func TestPublishedSnapshotIsolatedFromLiveLineage(t *testing.T) {
	ctx := context.Background()
	app, _ := newTestApp(t)
	sb := seedTracedBatch(t, app, "ISO-1")

	// 发布快照 v1：冻结 X1→WV v1 的边。
	draft, err := app.Lineage.CreateDraft(ctx, lineage.SnapshotInput{BatchID: sb.batch.ID, Label: "v1"})
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	pub, err := app.PublishSnapshot(ctx, draft.ID)
	if err != nil {
		t.Fatalf("publish snapshot: %v", err)
	}

	// 发布时刻：追溯 X1 应得到 WV v1。
	assertStripParamVersion(t, app, pub.ID, sb.x1.StripCode, sb.wv.Version)

	// 更换水汽参数版本：导入 WV v2 并替换 X1 的边，使实时谱系指向新版本。
	wv2, _, err := app.Atmos.ImportParameter(ctx, atmos.ParameterInput{
		ParamCode: sb.wv.ParamCode, ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v2",
		ValidFrom: sb.wv.ValidFrom, ValidTo: sb.wv.ValidTo,
		BBox: sb.wv.BBox, CRS: model.CRSEPSG4326, WVValue: 2.2, WVUncertainty: 0.02,
	})
	if err != nil {
		t.Fatalf("import WV v2: %v", err)
	}
	liveEdges, err := app.StripEdges(ctx, sb.x1.ID)
	if err != nil {
		t.Fatal(err)
	}
	oldEdgeID := activeEdgeID(t, liveEdges)
	if _, err := app.ReplaceEdge(ctx, matching.EdgeAction{
		EdgeID: oldEdgeID, Action: "replace", ReplaceParamID: wv2.ID,
	}, app.Now()); err != nil {
		t.Fatalf("replace edge with WV v2: %v", err)
	}

	// 实时谱系现在指向 WV v2，而已发布快照必须仍冻结在 v1（隔离核心断言）。
	liveAfter, err := app.StripEdges(ctx, sb.x1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if liveV := paramVersionOf(t, app, liveAfter, model.EdgeComplete); liveV != "v2" {
		t.Fatalf("live param version = %q, want v2 after replace", liveV)
	}
	assertStripParamVersion(t, app, pub.ID, sb.x1.StripCode, sb.wv.Version)
}

// assertStripParamVersion 断言快照内某条带追溯到的参数版本等于 want。
func assertStripParamVersion(t *testing.T, app *App, snapshotID, stripCode, want string) {
	t.Helper()
	entries, err := app.Lineage.TraceStrip(context.Background(), snapshotID, stripCode)
	if err != nil {
		t.Fatalf("trace strip %s in snapshot %s: %v", stripCode, snapshotID, err)
	}
	if len(entries) == 0 {
		t.Fatalf("snapshot %s has no frozen edge for strip %s", snapshotID, stripCode)
	}
	for _, e := range entries {
		if e.ParamVersion != want {
			t.Fatalf("snapshot trace for %s: param version = %q, want frozen %q",
				stripCode, e.ParamVersion, want)
		}
	}
}

// activeEdgeID 返回首个仍处于有效谱系（complete/confirmed）的边 ID。
func activeEdgeID(t *testing.T, edges []*model.LineageEdge) string {
	t.Helper()
	for _, e := range edges {
		if e.IsActive() {
			return e.ID
		}
	}
	t.Fatalf("no active edge to replace: %+v", edges)
	return ""
}

// paramVersionOf 返回给定状态边经实时参数仓库解析出的参数版本。
func paramVersionOf(t *testing.T, app *App, edges []*model.LineageEdge, status string) string {
	t.Helper()
	for _, e := range edges {
		if e.Status != status {
			continue
		}
		p, err := app.params.GetParameter(e.ParamID)
		if err != nil {
			t.Fatalf("get param %s: %v", e.ParamID, err)
		}
		return p.Version
	}
	return ""
}
