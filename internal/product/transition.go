package product

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/model"
)

// BatchAction 描述批次级状态迁移请求。
type BatchAction struct {
	BatchID string `json:"batch_id"`
	Target  string `json:"target"`
}

// TransitionBatch 执行批次状态机流转。
// 支持目标：pending_trace（开始追溯）、review（需复核）、
// published（发布）、sealed（封存）、discarded（废弃）。
// 封存操作会记录封存时间戳；任何流转都先校验合法性，
// 非法流转返回 ErrInvalidTransition。
func (s *Service) TransitionBatch(ctx context.Context, act BatchAction) (*model.ProductBatch, error) {
	batch, err := s.batches.GetBatch(act.BatchID)
	if err != nil {
		return nil, err
	}
	if err := batch.AllowTransition(act.Target); err != nil {
		return nil, err
	}
	sealedAt := int64(0)
	if act.Target == model.BatchSealed {
		sealedAt = s.now()
	}
	if err := s.batches.UpdateBatchStatus(batch.ID, act.Target, sealedAt); err != nil {
		return nil, err
	}
	batch.Status = act.Target
	batch.SealedAt = sealedAt
	return batch, nil
}

// BeginTrace 便捷入口：将批次从接收中推进到待追溯。
// 要求批次内至少存在一条条带，否则报 ErrBatchNotTraceable。
func (s *Service) BeginTrace(ctx context.Context, batchID string) (*model.ProductBatch, error) {
	batch, err := s.batches.GetBatch(batchID)
	if err != nil {
		return nil, err
	}
	if batch.Status != model.BatchReceiving {
		return nil, fmt.Errorf("%w: expected receiving, got %s", model.ErrBatchNotTraceable, batch.Status)
	}
	n, err := s.strips.CountStripsByBatch(batchID)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("%w: batch %s has no strips", model.ErrBatchNotTraceable, batchID)
	}
	return s.TransitionBatch(ctx, BatchAction{BatchID: batchID, Target: model.BatchPendingTrace})
}

// RequireSealed 校验批次已封存，供下游冻结读取使用。
func (s *Service) RequireSealed(ctx context.Context, batchID string) error {
	batch, err := s.batches.GetBatch(batchID)
	if err != nil {
		return err
	}
	if batch.Status != model.BatchSealed {
		return fmt.Errorf("%w: batch %s status %s", model.ErrInvalidTransition, batchID, batch.Status)
	}
	return nil
}
