package model

import "fmt"

// 影像条带状态。条带从导入到参与谱系追溯的状态推进：
//
//	imported → matched → traced → verified
const (
	StripImported = "imported" // 已导入：等待参数匹配
	StripMatched  = "matched"  // 已匹配：至少一条完整谱系边
	StripTraced   = "traced"   // 已追溯：不确定性传播完成
	StripVerified = "verified" // 已验证：谱系快照发布后锁定
)

// ImageStrip 是单条遥感影像条带。
// 条带是谱系追溯的基本单位：每一条带在采集时间窗与覆盖区域内
// 匹配一组大气参数，进而得到表面反射率的不确定性估计。
type ImageStrip struct {
	ID            string  `json:"id"`
	BatchID       string  `json:"batch_id"`
	StripCode     string  `json:"strip_code"`
	Sensor        string  `json:"sensor"`
	OrbitNo       int     `json:"orbit_no"`
	BBox          BBox    `json:"bbox"`
	AcquiredAt    int64   `json:"acquired_at_ms"`
	CRS           string  `json:"crs"`
	CloudCoverPct float64 `json:"cloud_cover_pct"`
	Status        string  `json:"status"`
	CreatedAt     int64   `json:"created_at_ms"`
}

// UniqueKey 返回条带的唯一键（批次内条带编码），用于幂等导入。
func (s *ImageStrip) UniqueKey() string {
	return fmt.Sprintf("%s:%s", s.BatchID, s.StripCode)
}

// AllowTransition 校验条带状态流转。
func (s *ImageStrip) AllowTransition(next string) error {
	allowed := map[string][]string{
		StripImported: {StripMatched},
		StripMatched:  {StripTraced},
		StripTraced:   {StripVerified},
		StripVerified: {},
	}
	ok := false
	for _, st := range allowed[s.Status] {
		if st == next {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf("%w: strip %s -> %s", ErrInvalidTransition, s.Status, next)
	}
	return nil
}

// HasTemporalOverlap 判断条带采集时刻是否落在给定时间窗内。
func (s *ImageStrip) HasTemporalOverlap(from, to int64) bool {
	return s.AcquiredAt >= from && s.AcquiredAt <= to
}
