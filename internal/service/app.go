// Package service 是应用编排层：组装各业务模块，提供端到端
// 业务流程（追溯、隔离、发布、封存）与跨模块一致性保证。
package service

import (
	"context"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/lineage"
	"task271-atmolineage/internal/matching"
	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/product"
	"task271-atmolineage/internal/propagate"
	"task271-atmolineage/internal/store"
)

// App 是应用根门面。所有 HTTP handler 与 --smoke-test 只与 App 交互。
type App struct {
	Batches   *product.Service
	Atmos     *atmos.Service
	Matching  *matching.Service
	Propagate *propagate.Service
	Lineage   *lineage.Service

	edges     *store.EdgeStore
	strips    *store.StripStore
	params    *store.ParameterStore
	items     *store.UncertaintyStore
	refresher *matching.BreakRefresher
	stats     *store.DB
	locker    *batchLocker
	newID     func() string
	now       func() int64
}

// New 组装应用。
func New(db *store.DB) *App {
	batches := store.NewBatchStore(db)
	strips := store.NewStripStore(db)
	params := store.NewParameterStore(db)
	edges := store.NewEdgeStore(db)
	snaps := store.NewSnapshotStore(db)
	items := store.NewUncertaintyStore(db)

	newID := NewID
	now := store.NowMillis

	prod := product.New(batches, strips, newID, now)
	at := atmos.New(params, newID, now)
	match := matching.New(edges, strips, batches, at, items, newID, now)
	prop := propagate.New(items, edges, strips, params, newID, now)
	lin := lineage.New(snaps, edges, strips, params, newID, now)

	return &App{
		Batches:   prod,
		Atmos:     at,
		Matching:  match,
		Propagate: prop,
		Lineage:   lin,
		edges:     edges,
		strips:    strips,
		params:    params,
		items:     items,
		refresher: matching.NewBreakRefresher(edges, params),
		stats:     db,
		locker:    newBatchLocker(),
		newID:     newID,
		now:       now,
	}
}

// DB 暴露底层存储（供统计查询）。
func (a *App) DB() *store.DB { return a.stats }

// WithBatchLock 包住批次关键操作：单产品谱系合并串行，
// 条带导入等只读/独立操作可并行。防止并发追溯与参数隔离
// 导致谱系边状态竞争。
func (a *App) WithBatchLock(batchID string, fn func() error) error {
	unlock := a.locker.lock(batchID)
	defer unlock()
	return fn()
}

// TraceBatch 执行完整追溯流水线（幂等，可重复执行）：
//  1. 收敛参数状态（按当前时刻自动判定过期）；
//  2. 断裂刷新：已过期/排除参数引用的活动边置为 broken（替代链断裂检测）；
//  3. 逐条带时空匹配，生成/复用谱系边；
//  4. 对已匹配条带执行不确定性传播；
//
// 返回 (匹配条带数, 传播条带数, 错误)。全程持有批次锁。
func (a *App) TraceBatch(ctx context.Context, batchID string) (int, int, error) {
	var matched, propagated int
	err := a.WithBatchLock(batchID, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := a.Atmos.ConvergeStatuses(ctx, a.now()); err != nil {
			return err
		}
		if _, err := a.refresher.RefreshBatch(ctx, batchID); err != nil {
			return err
		}
		m, _, err := a.Matching.MatchBatch(ctx, batchID, a.now())
		if err != nil {
			return err
		}
		matched = m
		p, err := a.Propagate.PropagateBatch(ctx, batchID)
		if err != nil {
			return err
		}
		propagated = p
		return nil
	})
	return matched, propagated, err
}

// IsolateParameter 隔离异常参数并修复谱系：
//  1. 参数置为 excluded（附原因）；
//  2. 引用它的候选/完整边全部置为断裂（替代链断裂检测）；
//  3. 删除这些断裂边遗留的误差项，使不确定度报告不再计入该参数贡献；
//  4. 受影响的已匹配/已追溯条带回退为 imported，等待重新匹配。
//
// 返回受影响条带数。调用方应在其批次锁上下文中执行。
func (a *App) IsolateParameter(ctx context.Context, paramID, reason string) (int, error) {
	if _, err := a.Atmos.ExcludeParameter(ctx, paramID, reason); err != nil {
		return 0, err
	}
	if _, err := a.refresher.RefreshForParam(ctx, paramID); err != nil {
		return 0, err
	}
	edges, err := a.edges.ListAllEdges()
	if err != nil {
		return 0, err
	}
	stripIDs := map[string]bool{}
	for _, e := range edges {
		if e.ParamID != paramID {
			continue
		}
		if e.Status != model.EdgeBroken && e.Status != model.EdgeReplaced {
			continue
		}
		// 边已断裂/替代：其遗留误差项仍在报告里计入该参数贡献，
		// 需删除，使总不确定度随即收敛。
		if err := a.items.DeleteByEdge(e.ID); err != nil {
			return 0, err
		}
		stripIDs[e.StripID] = true
	}
	affected := 0
	for sid := range stripIDs {
		st, err := a.strips.GetStrip(sid)
		if err != nil {
			continue
		}
		if st.Status == model.StripMatched || st.Status == model.StripTraced {
			if err := a.strips.UpdateStripStatus(sid, model.StripImported); err != nil {
				return affected, err
			}
			affected++
		}
	}
	return affected, nil
}
