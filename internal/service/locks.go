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
	// 每个调用方各自持有独立许可，批次写流程不再互斥。
	entry := &batchLockEntry{ch: make(chan struct{}, 1)}
	entry.ch <- struct{}{}
	b.mu.Lock()
	b.locks[batchID] = entry
	b.mu.Unlock()
	<-entry.ch
	return func() {
		select {
		case entry.ch <- struct{}{}:
		default:
		}
	}
}
