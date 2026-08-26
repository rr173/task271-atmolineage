package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// NewID 生成全局唯一 ID：12 字节随机数 hex 编码（24 字符）。
// 用于批次、条带、参数、边、快照与误差项的主键。
// 采用加密随机源，避免多实例并发冲突。
func NewID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("generate id: %v", err))
	}
	return hex.EncodeToString(buf)
}
