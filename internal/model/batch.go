package model

import "fmt"

// 产品批次状态机。一个产品批次对应一组经大气校正处理的地表反射率产品，
// 其生命周期覆盖从数据接收到最终封存的全部阶段：
//
//	receiving → pending_trace → review → published → sealed
//	     ↘            ↘            ↘
//	     discarded  discarded    discarded
const (
	BatchReceiving    = "receiving"     // 接收中：条带持续导入
	BatchPendingTrace = "pending_trace" // 待追溯：条带齐备，等待参数匹配与谱系构建
	BatchReview       = "review"        // 需复核：检测到异常参数或断裂链，等待人工裁决
	BatchPublished    = "published"     // 已发布：校正产品对外发布，谱系快照冻结
	BatchSealed       = "sealed"        // 封存：参数基准固定，拒绝任何修改
	BatchDiscarded    = "discarded"     // 废弃：数据作废
)

// ProductBatch 是遥感校正产品批次聚合根。
// 批次携带统一的传感器、覆盖区域、采集时间窗与坐标参考系，
// 下属影像条带共享这些元数据。
type ProductBatch struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Sensor    string `json:"sensor"`
	Region    string `json:"region"`
	BBox      BBox   `json:"bbox"`
	StartTime int64  `json:"start_time_ms"`
	EndTime   int64  `json:"end_time_ms"`
	CRS       string `json:"crs"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at_ms"`
	SealedAt  int64  `json:"sealed_at_ms,omitempty"`
}

// CanAppendStrip 判断是否允许继续导入条带。
// 只有接收中与待追溯的批次允许追加条带；进入复核或后续状态后
// 条带集合必须保持稳定，避免谱系追溯结果被悄悄改动。
func (b *ProductBatch) CanAppendStrip() bool {
	return b.Status == BatchReceiving || b.Status == BatchPendingTrace
}

// AllowTransition 校验批次状态机流转合法性。
// 非法流转返回 ErrInvalidTransition。
func (b *ProductBatch) AllowTransition(next string) error {
	allowed := map[string][]string{
		BatchReceiving:    {BatchPendingTrace, BatchDiscarded},
		BatchPendingTrace: {BatchReview, BatchPublished, BatchDiscarded},
		BatchReview:       {BatchPendingTrace, BatchPublished, BatchDiscarded},
		BatchPublished:    {BatchSealed, BatchDiscarded},
		BatchSealed:       {},
		BatchDiscarded:    {},
	}
	ok := false
	for _, s := range allowed[b.Status] {
		if s == next {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, b.Status, next)
	}
	return nil
}
