package service

import (
	"context"
	"errors"

	"task271-atmolineage/internal/matching"
	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/store"
)

// StripEdges 查询条带下全部谱系边。
func (a *App) StripEdges(ctx context.Context, stripID string) ([]*model.LineageEdge, error) {
	return a.edges.ListEdgesByStrip(stripID)
}

// ListAllEdges 查询全部谱系边。
func (a *App) ListAllEdges(ctx context.Context) ([]*model.LineageEdge, error) {
	return a.edges.ListAllEdges()
}

// ParamsStore 暴露参数仓库（供替代边校验使用）。
func (a *App) ParamsStore() *store.ParameterStore { return a.params }

// Now 返回当前 Unix 毫秒时间戳。
func (a *App) Now() int64 { return a.now() }

// IsolateWithLock 在批次锁内执行参数隔离，返回受影响条带数。
func (a *App) IsolateWithLock(ctx context.Context, paramID, reason string) (int, error) {
	// 找到引用该参数的任意条带以确定批次；找不到则无锁执行排除。
	batchID, err := a.batchOfParam(paramID)
	if errors.Is(err, model.ErrNotFound) || batchID == "" {
		return a.IsolateParameter(ctx, paramID, reason)
	}
	if err != nil {
		return 0, err
	}
	var affected int
	err = a.WithBatchLock(batchID, func() error {
		var e error
		affected, e = a.IsolateParameter(ctx, paramID, reason)
		return e
	})
	return affected, err
}

// PublishSnapshot 在批次锁内发布谱系快照，避免与追溯/替换并发写冻结边。
func (a *App) PublishSnapshot(ctx context.Context, snapshotID string) (*model.LineageSnapshot, error) {
	snap, err := a.Lineage.GetSnapshot(ctx, snapshotID)
	if err != nil {
		return nil, err
	}
	var out *model.LineageSnapshot
	err = a.WithBatchLock(snap.BatchID, func() error {
		var e error
		out, e = a.Lineage.Publish(ctx, snapshotID)
		return e
	})
	return out, err
}

// ReplaceEdge 在批次锁内执行替代，并与匹配模块共享同一锁域。
func (a *App) ReplaceEdge(ctx context.Context, act matching.EdgeAction, at int64) (*model.LineageEdge, error) {
	old, err := a.edges.GetEdge(act.EdgeID)
	if err != nil {
		return nil, err
	}
	st, err := a.strips.GetStrip(old.StripID)
	if err != nil {
		return nil, err
	}
	var out *model.LineageEdge
	err = a.WithBatchLock(st.BatchID, func() error {
		var e error
		out, e = a.Matching.ReplaceEdge(ctx, act, a.params, at)
		return e
	})
	return out, err
}

// batchOfParam 返回引用给定参数的条带所在批次。
func (a *App) batchOfParam(paramID string) (string, error) {
	edges, err := a.edges.ListAllEdges()
	if err != nil {
		return "", err
	}
	for _, e := range edges {
		if e.ParamID == paramID {
			st, err := a.strips.GetStrip(e.StripID)
			if err != nil {
				continue
			}
			return st.BatchID, nil
		}
	}
	return "", model.ErrNotFound
}
