package service

import (
	"sync"
)

// batchLocker 提供批次级互斥：同一批次同一时刻只允许一个
// 写流程（追溯/隔离/发布/封存）执行；不同批次互不阻塞，
// 支撑条带并行导入与跨批次并发查询。
//
// 同一批次的并发追溯必须串行，否则两条 MatchStrip 会同时
// 执行 GetEdgeByPair → CreateEdge，一条命中 UNIQUE 冲突直接报错，
// 或各自选中不同参数留下多条有效谱系边，导致不确定度重复累加。
type batchLocker struct {
	mu    sync.Mutex
	locks map[string]*batchLockEntry
}

// batchLockEntry 是单个批次的互斥量与引用计数。
// refs 记录“已登记但尚未释放”的持锁请求数：包含当前持锁者
// 与正在 entry.mu 上排队等待的请求。refs 归零时该条目可安全
// 从 map 移除——此时既无人持锁也无人等待。
type batchLockEntry struct {
	mu   sync.Mutex
	refs int
}

func newBatchLocker() *batchLocker {
	return &batchLocker{locks: map[string]*batchLockEntry{}}
}

// lock 获取批次锁并返回释放函数。同一 batchID 的并发请求
// 在同一 entry.mu 上排队，保证单产品谱系合并串行。
//
// 引用计数保证条目生命周期正确：refs 在登记时自增、在释放时
// 自减，且两者都在 batchLocker.mu 保护下进行，故 refs 归零
// 与删除对其它请求可见为全序——新请求要么复用现存条目
// （refs>0，不会误删），要么在条目删除后创建全新条目，
// 不会拿到“即将被删”的条目。
func (b *batchLocker) lock(batchID string) func() {
	b.mu.Lock()
	entry, ok := b.locks[batchID]
	if !ok {
		entry = &batchLockEntry{refs: 1}
		b.locks[batchID] = entry
	} else {
		entry.refs++
	}
	b.mu.Unlock()

	entry.mu.Lock() // 阻塞直到轮到本调用方

	return func() {
		entry.mu.Unlock()
		b.mu.Lock()
		entry.refs--
		if entry.refs <= 0 {
			delete(b.locks, batchID)
		}
		b.mu.Unlock()
	}
}
