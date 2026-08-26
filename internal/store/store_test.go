package store

import (
	"path/filepath"
	"testing"

	"task271-atmolineage/internal/model"
)

func TestEdgePairUniqueAndSnapshotFreezeIdempotent(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	batches := NewBatchStore(db)
	strips := NewStripStore(db)
	params := NewParameterStore(db)
	edges := NewEdgeStore(db)
	snaps := NewSnapshotStore(db)

	now := int64(1_760_000_000_000)
	b := &model.ProductBatch{
		ID: "b1", Code: "B-STORE", Sensor: "S2", Region: "r",
		BBox: model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: now - 1000, EndTime: now + 1000, CRS: model.CRSEPSG4326,
		Status: model.BatchReceiving, CreatedAt: now,
	}
	if err := batches.CreateBatch(b); err != nil {
		t.Fatal(err)
	}
	st := &model.ImageStrip{
		ID: "s1", BatchID: b.ID, StripCode: "X1", Sensor: "S2", OrbitNo: 1,
		BBox: b.BBox, AcquiredAt: now, CRS: model.CRSEPSG4326, Status: model.StripImported, CreatedAt: now,
	}
	if err := strips.CreateStrip(st); err != nil {
		t.Fatal(err)
	}
	p := &model.AtmosParameter{
		ID: "p1", ParamCode: "WV", ParamType: model.ParamTypeWV, SourceProduct: "GFS", Version: "v1",
		ValidFrom: now - 1000, ValidTo: now + 1000, BBox: b.BBox, CRS: model.CRSEPSG4326,
		WVValue: 2, WVUncertainty: 0.02, Status: model.ParamRaw, CreatedAt: now,
	}
	if err := params.CreateParameter(p); err != nil {
		t.Fatal(err)
	}
	e := &model.LineageEdge{
		ID: "e1", StripID: st.ID, ParamID: p.ID, MatchKind: model.MatchTemporalSpatial,
		MatchScore: 0.9, Status: model.EdgeComplete, CreatedAt: now,
	}
	if err := edges.CreateEdge(e); err != nil {
		t.Fatal(err)
	}
	dup := *e
	dup.ID = "e2"
	if err := edges.CreateEdge(&dup); err != model.ErrDuplicate {
		t.Fatalf("duplicate pair err = %v, want ErrDuplicate", err)
	}

	snap := &model.LineageSnapshot{
		ID: "snap1", BatchID: b.ID, Version: 1, Label: "v1",
		Status: model.SnapshotDraft, CreatedAt: now,
	}
	if err := snaps.CreateSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	se := &model.SnapshotEdge{
		SnapshotID: snap.ID, EdgeID: e.ID, StripCode: st.StripCode,
		ParamCode: p.ParamCode, ParamType: p.ParamType, ParamVersion: p.Version,
		EdgeStatus: e.Status, MatchScore: e.MatchScore,
	}
	if err := snaps.FreezeEdge(se); err != nil {
		t.Fatal(err)
	}
	if err := snaps.FreezeEdge(se); err != nil {
		t.Fatalf("idempotent freeze: %v", err)
	}
	got, err := snaps.ListSnapshotEdges(snap.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("frozen edges = %d, want 1", len(got))
	}
}
