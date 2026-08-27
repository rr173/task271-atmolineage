package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestWithBatchLockReleasesOnError 验证批次锁在 fn 返回错误（含
// ctx 取消）后必须被释放，否则同一批次的下一次 WithBatchLock
// 会永久阻塞，产品批次再也无法开始新的追溯。
func TestWithBatchLockReleasesOnError(t *testing.T) {
	app, _ := newTestApp(t)
	const batchID = "lock-test-batch"

	// 第一次调用：fn 返回错误，锁必须被释放。
	err := app.WithBatchLock(batchID, func() error {
		return errors.New("boom")
	})
	if err == nil || err.Error() != "boom" {
		t.Fatalf("first call: got err=%v, want boom", err)
	}

	// 第二次调用应立即获取到锁，不再阻塞。
	done := make(chan struct{})
	go func() {
		_ = app.WithBatchLock(batchID, func() error { return nil })
		close(done)
	}()
	select {
	case <-done:
		// ok
	case <-time.After(2 * time.Second):
		t.Fatal("second WithBatchLock blocked: lock was not released after first error")
	}
}

// TestWithBatchLockReleasesOnCtxCancel 验证 ctx 取消导致 fn 早返回
// 后锁被释放——这是“追溯被取消后批次锁死”的直接复现场景。
func TestWithBatchLockReleasesOnCtxCancel(t *testing.T) {
	app, _ := newTestApp(t)
	const batchID = "cancel-test-batch"

	ctx, cancel := context.WithCancel(context.Background())
	// 在锁内等待，外部取消 ctx 使 TraceBatch 内部的 ctx.Err() 触发返回。
	err := app.WithBatchLock(batchID, func() error {
		cancel() // 模拟取消发生在持有锁期间
		<-ctx.Done()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got err=%v, want context.Canceled", err)
	}

	// 同一批次应能立即重新加锁。
	done := make(chan struct{})
	go func() {
		_ = app.WithBatchLock(batchID, func() error { return nil })
		close(done)
	}()
	select {
	case <-done:
		// ok
	case <-time.After(2 * time.Second):
		t.Fatal("batch locked after ctx cancel: lock was not released")
	}
}
