package store

import "time"

// timeNow 是 store 层统一的时间来源，默认为系统当前时间，
// 测试可通过替换该变量注入固定时刻。
var timeNow = func() int64 {
	return time.Now().UnixMilli()
}

// SetTimeNow 供测试注入时间源；传入 nil 恢复默认。
func SetTimeNow(fn func() int64) {
	if fn == nil {
		timeNow = func() int64 { return time.Now().UnixMilli() }
		return
	}
	timeNow = fn
}
