package model

// 坐标参考系白名单。遥感产品的空间定位必须显式声明 CRS，
// 否则空间匹配无法判定，服务直接拒绝接收（ErrInvalidCRS）。
const (
	// CRSEPSG4326 为 WGS84 经纬度地理坐标（度）。
	CRSEPSG4326 = "EPSG:4326"
	// CRSEPSG3857 为 Web 墨卡托投影（米）。
	CRSEPSG3857 = "EPSG:3857"
	// CRSEPSG32650 为 UTM 50N 投影（米），常见于中国区域影像。
	CRSEPSG32650 = "EPSG:32650"
)

// IsKnownCRS 判断坐标参考系是否在服务登记范围内。
// 只有明确登记过的 CRS 才允许参与时空匹配，避免不同坐标系
// 的经纬度与米制数值被混算。
func IsKnownCRS(crs string) bool {
	switch crs {
	case CRSEPSG4326, CRSEPSG3857, CRSEPSG32650:
		return true
	default:
		return false
	}
}

// BBox 是轴对齐经纬度/投影边界框，用于条带与参数的空间覆盖判定。
// 遥感条带与大气参数产品均以覆盖区域而非点位置表达空间范围，
// 匹配时以两个边界框是否相交作为空间候选条件。
type BBox struct {
	MinLon float64 `json:"min_lon"`
	MaxLon float64 `json:"max_lon"`
	MinLat float64 `json:"min_lat"`
	MaxLat float64 `json:"max_lat"`
}

// Intersects 返回两个边界框是否存在重叠区域。
// 采用半开区间语义 [min, max)，恰好相邻的边界视为不重叠。
func (b BBox) Intersects(o BBox) bool {
	if b.MaxLon <= o.MinLon || o.MaxLon <= b.MinLon {
		return false
	}
	if b.MaxLat <= o.MinLat || o.MaxLat <= b.MinLat {
		return false
	}
	return true
}

// Contains 返回边界框是否完全包含另一个边界框（含边界）。
func (b BBox) Contains(o BBox) bool {
	return b.MinLon <= o.MinLon && o.MaxLon <= b.MaxLon &&
		b.MinLat <= o.MinLat && o.MaxLat <= b.MaxLat
}

// OverlapRatio 计算两个边界框的重叠面积占自身面积的比例，
// 用于匹配打分：完全覆盖为 1.0，无重叠为 0.0。
func (b BBox) OverlapRatio(o BBox) float64 {
	interW := min(b.MaxLon, o.MaxLon) - max(b.MinLon, o.MinLon)
	interH := min(b.MaxLat, o.MaxLat) - max(b.MinLat, o.MinLat)
	if interW <= 0 || interH <= 0 {
		return 0.0
	}
	selfArea := (b.MaxLon - b.MinLon) * (b.MaxLat - b.MinLat)
	if selfArea <= 0 {
		return 0.0
	}
	return (interW * interH) / selfArea
}

// SpanDegrees 返回边界框经度跨度，用于粗粒度网格分桶。
func (b BBox) SpanDegrees() float64 {
	return b.MaxLon - b.MinLon
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
