package lineage

import (
	"context"

	"task271-atmolineage/internal/model"
)

// LatestPublished 返回批次最新已发布快照；无则返回 (nil, nil)。
func (s *Service) LatestPublished(ctx context.Context, batchID string) (*model.LineageSnapshot, error) {
	all, err := s.snapshots.ListSnapshotsByBatch(batchID)
	if err != nil {
		return nil, err
	}
	for _, snap := range all { // 已按版本倒序
		if snap.Status == model.SnapshotPublished {
			return snap, nil
		}
	}
	return nil, nil
}

// PublishLatest 便捷入口：若批次存在草稿快照则发布最新草稿，
// 否则自动创建并发布 v1。
func (s *Service) PublishLatest(ctx context.Context, batchID string) (*model.LineageSnapshot, error) {
	all, err := s.snapshots.ListSnapshotsByBatch(batchID)
	if err != nil {
		return nil, err
	}
	for _, snap := range all {
		if snap.Status == model.SnapshotDraft {
			return s.Publish(ctx, snap.ID)
		}
	}
	draft, err := s.CreateDraft(ctx, SnapshotInput{BatchID: batchID, Label: "auto"})
	if err != nil {
		return nil, err
	}
	return s.Publish(ctx, draft.ID)
}
