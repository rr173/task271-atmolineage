// Package lineage 负责参数谱系快照的创建、发布与替代。
// 快照发布后不可变：冻结当时的全部活动谱系边与参数基准，
// 产品批次封存后以最新发布快照作为追溯依据。
package lineage

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/store"
)

// Service 是谱系快照模块的服务门面。
type Service struct {
	snapshots *store.SnapshotStore
	edges     *store.EdgeStore
	strips    *store.StripStore
	params    *store.ParameterStore
	newID     func() string
	now       func() int64
}

// New 构造谱系快照模块服务。
func New(snapshots *store.SnapshotStore, edges *store.EdgeStore, strips *store.StripStore,
	params *store.ParameterStore, newID func() string, now func() int64) *Service {
	return &Service{snapshots: snapshots, edges: edges, strips: strips, params: params, newID: newID, now: now}
}

// SnapshotInput 是创建快照的入参。
type SnapshotInput struct {
	BatchID string `json:"batch_id"`
	Label   string `json:"label"`
}

// CreateDraft 为批次创建草稿快照（版本号自动递增）。
// 草稿仅记录批次归属，不冻结内容；发布时才执行冻结。
func (s *Service) CreateDraft(ctx context.Context, in SnapshotInput) (*model.LineageSnapshot, error) {
	version, err := s.snapshots.NextVersion(in.BatchID)
	if err != nil {
		return nil, err
	}
	snap := &model.LineageSnapshot{
		ID:        s.newID(),
		BatchID:   in.BatchID,
		Version:   version,
		Label:     in.Label,
		Status:    model.SnapshotDraft,
		CreatedAt: s.now(),
	}
	if err := s.snapshots.CreateSnapshot(snap); err != nil {
		return nil, err
	}
	return snap, nil
}

// Publish 发布快照：冻结批次下全部活动谱系边并置为发布。
// 已发布快照不可再次修改；再次发布需创建新版本。
func (s *Service) Publish(ctx context.Context, snapshotID string) (*model.LineageSnapshot, error) {
	snap, err := s.snapshots.GetSnapshot(snapshotID)
	if err != nil {
		return nil, err
	}
	if snap.Status == model.SnapshotPublished {
		return snap, nil // 幂等
	}
	if err := snap.AllowTransition(model.SnapshotPublished); err != nil {
		return nil, err
	}
	frozen, err := s.freezeEdges(ctx, snap)
	if err != nil {
		return nil, fmt.Errorf("freeze edges: %w", err)
	}
	if frozen == 0 {
		return nil, fmt.Errorf("%w: snapshot %s has no active edges to freeze", model.ErrEdgeNotComplete, snapshotID)
	}
	if err := s.snapshots.UpdateSnapshotStatus(snapshotID, model.SnapshotPublished, s.now(), ""); err != nil {
		return nil, err
	}
	snap.Status = model.SnapshotPublished
	snap.PublishedAt = s.now()
	return snap, nil
}

// Supersede 用新版本替代已发布快照：旧快照 → superseded。
// 新快照必须先创建草稿并发布，替代关系记录在新快照的批次版本上。
func (s *Service) Supersede(ctx context.Context, oldID string) (*model.LineageSnapshot, error) {
	old, err := s.snapshots.GetSnapshot(oldID)
	if err != nil {
		return nil, err
	}
	if old.Status != model.SnapshotPublished {
		return nil, fmt.Errorf("%w: snapshot %s not published", model.ErrInvalidTransition, oldID)
	}
	newest, err := s.snapshots.ListSnapshotsByBatch(old.BatchID)
	if err != nil {
		return nil, err
	}
	if len(newest) == 0 || newest[0].ID == oldID {
		return nil, fmt.Errorf("%w: no newer snapshot exists for batch %s", model.ErrNotFound, old.BatchID)
	}
	next := newest[0]
	if next.Status != model.SnapshotPublished {
		return nil, fmt.Errorf("%w: newest snapshot %s not published", model.ErrInvalidTransition, next.ID)
	}
	if err := s.snapshots.UpdateSnapshotStatus(oldID, model.SnapshotSuperseded, 0, next.ID); err != nil {
		return nil, err
	}
	old.Status = model.SnapshotSuperseded
	old.SupersededBy = next.ID
	return old, nil
}

// GetSnapshot 查询快照。
func (s *Service) GetSnapshot(ctx context.Context, id string) (*model.LineageSnapshot, error) {
	return s.snapshots.GetSnapshot(id)
}

// ListByBatch 列出批次下全部快照。
func (s *Service) ListByBatch(ctx context.Context, batchID string) ([]*model.LineageSnapshot, error) {
	return s.snapshots.ListSnapshotsByBatch(batchID)
}

// ListAll 列出全部快照。
func (s *Service) ListAll(ctx context.Context) ([]*model.LineageSnapshot, error) {
	return s.snapshots.ListSnapshots()
}
