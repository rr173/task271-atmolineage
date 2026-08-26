// Package product 负责校正产品批次与影像条带的生命周期管理：
// 批次创建、条带导入（幂等）、状态流转。它是谱系追溯的入口聚合。
package product

import (
	"context"
	"fmt"

	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/store"
)

// Service 是产品模块的服务门面。
type Service struct {
	batches *store.BatchStore
	strips  *store.StripStore
	newID   func() string
	now     func() int64
}

// New 构造产品模块服务。
func New(batches *store.BatchStore, strips *store.StripStore, newID func() string, now func() int64) *Service {
	return &Service{batches: batches, strips: strips, newID: newID, now: now}
}

// BatchInput 是创建批次的入参。
type BatchInput struct {
	Code      string     `json:"code"`
	Sensor    string     `json:"sensor"`
	Region    string     `json:"region"`
	BBox      model.BBox `json:"bbox"`
	StartTime int64      `json:"start_time_ms"`
	EndTime   int64      `json:"end_time_ms"`
	CRS       string     `json:"crs"`
}

// CreateBatch 创建产品批次并执行入参校验：
//   - CRS 必须登记（拒绝坐标参考系不明）；
//   - 时间窗不得倒置；
//   - 空间范围不得倒置。
func (s *Service) CreateBatch(ctx context.Context, in BatchInput) (*model.ProductBatch, error) {
	if !model.IsKnownCRS(in.CRS) {
		return nil, fmt.Errorf("%w: %q", model.ErrInvalidCRS, in.CRS)
	}
	if in.EndTime < in.StartTime {
		return nil, fmt.Errorf("%w: [%d, %d]", model.ErrInvalidTimeRange, in.StartTime, in.EndTime)
	}
	if in.BBox.MaxLon < in.BBox.MinLon || in.BBox.MaxLat < in.BBox.MinLat {
		return nil, fmt.Errorf("%w: %+v", model.ErrInvalidSpatialRange, in.BBox)
	}
	b := &model.ProductBatch{
		ID:        s.newID(),
		Code:      in.Code,
		Sensor:    in.Sensor,
		Region:    in.Region,
		BBox:      in.BBox,
		StartTime: in.StartTime,
		EndTime:   in.EndTime,
		CRS:       in.CRS,
		Status:    model.BatchReceiving,
		CreatedAt: s.now(),
	}
	if err := s.batches.CreateBatch(b); err != nil {
		return nil, err
	}
	return b, nil
}

// StripInput 是导入条带的入参。
type StripInput struct {
	BatchID       string     `json:"batch_id"`
	StripCode     string     `json:"strip_code"`
	Sensor        string     `json:"sensor"`
	OrbitNo       int        `json:"orbit_no"`
	BBox          model.BBox `json:"bbox"`
	AcquiredAt    int64      `json:"acquired_at_ms"`
	CRS           string     `json:"crs"`
	CloudCoverPct float64    `json:"cloud_cover_pct"`
}

// ImportStrip 向批次导入一条影像条带。
// 幂等语义：批次内条带编码已存在时返回已有条带而非报错，
// 便于条带源重复投递。已封存批次拒绝导入。
func (s *Service) ImportStrip(ctx context.Context, in StripInput) (*model.ImageStrip, bool, error) {
	batch, err := s.batches.GetBatch(in.BatchID)
	if err != nil {
		return nil, false, err
	}
	if !model.IsKnownCRS(in.CRS) {
		return nil, false, fmt.Errorf("%w: %q", model.ErrInvalidCRS, in.CRS)
	}
	if !batch.CanAppendStrip() {
		if batch.Status == model.BatchSealed {
			return nil, false, fmt.Errorf("%w: batch %s", model.ErrSealedModification, batch.ID)
		}
		return nil, false, fmt.Errorf("%w: batch status %s", model.ErrInvalidTransition, batch.Status)
	}
	if in.CloudCoverPct < 0 || in.CloudCoverPct > 100 {
		return nil, false, fmt.Errorf("cloud cover must be in [0,100], got %v", in.CloudCoverPct)
	}
	if existing, err := s.strips.GetStripByCode(in.BatchID, in.StripCode); err == nil {
		return existing, false, nil // 幂等：已存在
	} else if err != model.ErrNotFound {
		return nil, false, err
	}
	st := &model.ImageStrip{
		ID:            s.newID(),
		BatchID:       in.BatchID,
		StripCode:     in.StripCode,
		Sensor:        in.Sensor,
		OrbitNo:       in.OrbitNo,
		BBox:          in.BBox,
		AcquiredAt:    in.AcquiredAt,
		CRS:           in.CRS,
		CloudCoverPct: in.CloudCoverPct,
		Status:        model.StripImported,
		CreatedAt:     s.now(),
	}
	if err := s.strips.CreateStrip(st); err != nil {
		return nil, false, err
	}
	return st, true, nil
}

// GetBatch 查询批次。
func (s *Service) GetBatch(ctx context.Context, id string) (*model.ProductBatch, error) {
	return s.batches.GetBatch(id)
}

// GetBatchByCode 按编码查询批次。
func (s *Service) GetBatchByCode(ctx context.Context, code string) (*model.ProductBatch, error) {
	return s.batches.GetBatchByCode(code)
}

// ListBatches 列出全部批次。
func (s *Service) ListBatches(ctx context.Context) ([]*model.ProductBatch, error) {
	return s.batches.ListBatches()
}

// ListStrips 列出批次下全部条带。
func (s *Service) ListStrips(ctx context.Context, batchID string) ([]*model.ImageStrip, error) {
	return s.strips.ListStripsByBatch(batchID)
}
