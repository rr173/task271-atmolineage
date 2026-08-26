// Package model 定义卫星遥感大气校正参数谱系服务的核心实体、
// 领域错误与跨模块共用的值对象。
package model

import "errors"

// 领域错误集合。所有业务包与 store 层统一引用这些哨兵错误，
// httpapi 层依据它们映射为 HTTP 状态码，保证错误语义单一来源。
var (
	// ErrNotFound 表示按 ID 查询的资源不存在。
	ErrNotFound = errors.New("resource not found")
	// ErrDuplicate 表示违反唯一键约束（条带编码、参数编码、批次编码等）。
	ErrDuplicate = errors.New("duplicate unique key")
	// ErrInvalidCRS 表示坐标参考系缺失或未登记。
	ErrInvalidCRS = errors.New("coordinate reference system missing or unsupported")
	// ErrInvalidTimeRange 表示时间区间倒置（结束早于开始）。
	ErrInvalidTimeRange = errors.New("time range end precedes start")
	// ErrInvalidSpatialRange 表示空间范围倒置（max < min）。
	ErrInvalidSpatialRange = errors.New("spatial range max precedes min")
	// ErrInvalidTransition 表示状态机不允许的状态流转。
	ErrInvalidTransition = errors.New("invalid status transition")
	// ErrSealedModification 表示对已封存产品批次或其下属数据的修改被拒绝。
	ErrSealedModification = errors.New("modification to sealed batch is forbidden")
	// ErrCycleDetected 表示谱系边图中检测到替代环。
	ErrCycleDetected = errors.New("lineage replacement cycle detected")
	// ErrParamExcluded 表示引用了已被排除的参数。
	ErrParamExcluded = errors.New("parameter is excluded")
	// ErrSnapshotFrozen 表示试图修改已发布的谱系快照。
	ErrSnapshotFrozen = errors.New("published snapshot is immutable")
	// ErrNoCandidate 表示没有可用的候选匹配。
	ErrNoCandidate = errors.New("no candidate matching edge")
	// ErrBatchNotTraceable 表示批次尚未进入待追溯状态。
	ErrBatchNotTraceable = errors.New("batch is not in traceable status")
	// ErrEdgeNotComplete 表示谱系边未处于完整状态。
	ErrEdgeNotComplete = errors.New("edge is not complete")
)
