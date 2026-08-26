package service

import (
	"sync"
)

// batchLocker 提供批次级互斥：同一批次同一时刻只允许一个
// 写流程（追溯/隔离/发布/封存）执行；不同批次互不阻塞，
// 支撑条带并行导入与跨批次并发查询。
type batchLocker struct {
	mu    sync.Mutex
	locks map[string]*batchLockEntry
}

type batchLockEntry struct {
	refs int
	ch   chan struct{}
}

func newBatchLocker() *batchLocker {
	return &batchLocker{locks: map[string]*batchLockEntry{}}
}

// lock 获取批次锁并返回释放函数。内部用 channel 信号量实现
// 公平的写者等待队列。
func (b *batchLocker) lock(batchID string) func() {
	b.mu.Lock()
	entry, ok := b.locks[batchID]
	if !ok {
		entry = &batchLockEntry{ch: make(chan struct{}, 1)}
		entry.ch <- struct{}{} // 初始为空闲
		b.locks[batchID] = entry
	}
	entry.refs++
	b.mu.Unlock()

	<-entry.ch // 等待写者许可

	return func() {
		entry.ch <- struct{}{} // 归还许可
		b.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(b.locks, batchID)
		}
		b.mu.Unlock()
	}
}
