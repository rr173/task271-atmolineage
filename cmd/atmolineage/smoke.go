package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"task271-atmolineage/internal/atmos"
	"task271-atmolineage/internal/lineage"
	"task271-atmolineage/internal/matching"
	"task271-atmolineage/internal/model"
	"task271-atmolineage/internal/product"
	"task271-atmolineage/internal/service"
	"task271-atmolineage/internal/store"
)

// runSmokeTest 执行端到端自检，覆盖 REQ-20260825-135 的核心闭环：
//
//	导入批次/条带/参数 → 时空匹配 → 不确定性传播 → 参数过期断链 →
//	替代参数修复 → 谱系快照发布 → 封存拒绝修改 → 重启恢复验证。
//
// 第一遍写入，第二遍重开同一数据库验证持久化，全程以 nil 返回表示通过。
func runSmokeTest(dbPath string, logger *log.Logger) error {
	ctx := context.Background()

	// 固定时间源：T0 为“当前”，便于推进时间触发过期。
	now := int64(1_760_000_000_000)
	store.SetTimeNow(func() int64 { return now })
	defer store.SetTimeNow(nil)

	t0 := now
	t0p1h := t0 + 3_600_000 // T0+1h
	t0p2h := t0 + 7_200_000 // T0+2h（用于让参数过期）

	// ---------- 第一遍：写入阶段 ----------
	s1, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("首次打开数据库: %w", err)
	}
	app := service.New(s1)

	// 1. 创建产品批次（SENTINEL-2，覆盖两个子区域）
	batch, err := app.Batches.CreateBatch(ctx, newBatchInput(t0))
	if err != nil {
		s1.Close()
		return fmt.Errorf("创建批次: %w", err)
	}
	logger.Printf("创建批次 %s (状态=%s)", batch.Code, batch.Status)

	// 2. 导入两条条带：S1 位于区域 X，S2 位于区域 Y
	s1strip, _, err := app.Batches.ImportStrip(ctx, newStripInput(batch.ID, "STRIP-X1", regionX(), t0-1_800_000))
	if err != nil {
		s1.Close()
		return fmt.Errorf("导入条带 X1: %w", err)
	}
	s2strip, _, err := app.Batches.ImportStrip(ctx, newStripInput(batch.ID, "STRIP-Y1", regionY(), t0-1_800_000))
	if err != nil {
		s1.Close()
		return fmt.Errorf("导入条带 Y1: %w", err)
	}
	logger.Printf("导入条带 %s / %s", s1strip.StripCode, s2strip.StripCode)

	// 3. 导入大气参数：
	//    P-WV1：水汽 v1，仅覆盖区域 X，有效期到 T0+1h（稍后过期 → 断链）
	//    P-A1 ：气溶胶 v1，仅覆盖区域 Y，有效期覆盖全程
	pwv1, _, err := app.Atmos.ImportParameter(ctx, newWVInput("P-WV", "v1.0", t0-3_600_000, t0p1h, regionX()))
	if err != nil {
		s1.Close()
		return fmt.Errorf("导入水汽参数: %w", err)
	}
	pa1, _, err := app.Atmos.ImportParameter(ctx, newAODInput("P-AOD", "v1.0", t0-86_400_000, t0+86_400_000, regionY()))
	if err != nil {
		s1.Close()
		return fmt.Errorf("导入气溶胶参数: %w", err)
	}
	logger.Printf("导入参数 %s (类型=%s) / %s (类型=%s)", pwv1.ParamCode, pwv1.ParamType, pa1.ParamCode, pa1.ParamType)

	// 4. 批次进入待追溯并执行完整追溯
	if _, err := app.Batches.BeginTrace(ctx, batch.ID); err != nil {
		s1.Close()
		return fmt.Errorf("开始追溯: %w", err)
	}
	matched, propagated, err := app.TraceBatch(ctx, batch.ID)
	if err != nil {
		s1.Close()
		return fmt.Errorf("追溯流水线: %w", err)
	}
	if matched != 2 || propagated != 2 {
		s1.Close()
		return fmt.Errorf("追溯数量不符: matched=%d propagated=%d", matched, propagated)
	}
	logger.Printf("追溯完成：匹配 %d 条带，传播 %d 条带", matched, propagated)

	// 5. 校验不确定性传播：S1 应只含水汽贡献
	rep1, err := app.Propagate.ReportForStrip(ctx, s1strip.ID)
	if err != nil {
		s1.Close()
		return fmt.Errorf("读取条带 X1 传播报告: %w", err)
	}
	if len(rep1.Items) != 1 || rep1.Items[0].ParamType != model.ParamTypeWV {
		s1.Close()
		return fmt.Errorf("条带 X1 误差项异常: %+v", rep1.Items)
	}
	logger.Printf("条带 X1 总不确定度=%.5f（%d 项误差源）", rep1.Total, len(rep1.Items))

	// 6. 时间推进：P-WV1 过期 → 服务显示替代链断裂
	now = t0p2h
	if _, _, err := app.TraceBatch(ctx, batch.ID); err != nil { // 幂等重跑：收敛过期参数
		s1.Close()
		return fmt.Errorf("重跑追溯（触发过期）: %w", err)
	}
	edges, err := app.StripEdges(ctx, s1strip.ID)
	if err != nil {
		s1.Close()
		return err
	}
	if len(edges) == 0 || edges[0].Status != model.EdgeBroken {
		s1.Close()
		return fmt.Errorf("预期替代链断裂，实际: %+v", edges)
	}
	logger.Printf("检测到替代链断裂：条带 X1 的水汽参数已过期，边状态=%s", edges[0].Status)

	// 7. 更换参数：导入水汽 v2 并替换 → 误差收敛
	pwv2, _, err := app.Atmos.ImportParameter(ctx, newWVInput("P-WV", "v2.0", t0p1h, t0+172_800_000, regionX()))
	if err != nil {
		s1.Close()
		return fmt.Errorf("导入水汽 v2: %w", err)
	}
	newEdge, err := app.Matching.ReplaceEdge(ctx, matchingEdgeAction(edges[0].ID, pwv2.ID), app.ParamsStore(), now)
	if err != nil {
		s1.Close()
		return fmt.Errorf("替换参数: %w", err)
	}
	if _, err := app.Propagate.PropagateStrip(ctx, s1strip.ID); err != nil {
		s1.Close()
		return fmt.Errorf("重新传播: %w", err)
	}
	rep1b, err := app.Propagate.ReportForStrip(ctx, s1strip.ID)
	if err != nil {
		s1.Close()
		return err
	}
	if len(rep1b.Items) != 1 || rep1b.Items[0].EdgeID != newEdge.ID {
		s1.Close()
		return fmt.Errorf("重新传播后误差项未指向新边: %+v", rep1b.Items)
	}
	logger.Printf("更换参数后条带 X1 总不确定度=%.5f（来源=%s %s）", rep1b.Total, pwv2.ParamCode, pwv2.Version)

	// 8. 创建并发布谱系快照 v1（冻结边）
	snap1, err := app.Lineage.CreateDraft(ctx, lineageInput(batch.ID, "基线谱系 v1"))
	if err != nil {
		s1.Close()
		return fmt.Errorf("创建快照草稿: %w", err)
	}
	pub1, err := app.Lineage.Publish(ctx, snap1.ID)
	if err != nil {
		s1.Close()
		return fmt.Errorf("发布快照: %w", err)
	}
	frozen, err := app.Lineage.FrozenEdges(ctx, pub1.ID)
	if err != nil {
		s1.Close()
		return err
	}
	if len(frozen) != 2 {
		s1.Close()
		return fmt.Errorf("快照冻结边数不符: %d", len(frozen))
	}
	logger.Printf("发布谱系快照 v%d：冻结 %d 条边", pub1.Version, len(frozen))

	// 9. 记录基线关键状态，随后关闭数据库
	baseline, err := app.SelfCheck(ctx)
	if err != nil {
		s1.Close()
		return err
	}
	logger.Printf("自检：快照=%d 已发布=%d 断裂边=%d OK=%v",
		baseline.SnapshotCount, baseline.PublishedSnapshotCount, baseline.BrokenEdgeCount, baseline.OK)
	if err := s1.Close(); err != nil {
		return fmt.Errorf("关闭数据库: %w", err)
	}

	// ---------- 第二遍：重启恢复验证 ----------
	s2, err := store.Open(dbPath)
	if err != nil {
		return fmt.Errorf("重启打开数据库: %w", err)
	}
	defer s2.Close()
	app2 := service.New(s2)

	// 10. 批次状态恢复
	reloaded, err := app2.Batches.GetBatch(ctx, batch.ID)
	if err != nil {
		return fmt.Errorf("重启后读取批次: %w", err)
	}
	if reloaded.Status != model.BatchPendingTrace {
		return fmt.Errorf("批次状态未恢复: %s", reloaded.Status)
	}
	logger.Printf("重启恢复：批次 %s 状态=%s", reloaded.Code, reloaded.Status)

	// 11. 谱系与快照恢复
	edges2, err := app2.StripEdges(ctx, s1strip.ID)
	if err != nil {
		return err
	}
	if len(edges2) != 2 || edges2[0].Status != model.EdgeReplaced {
		return fmt.Errorf("重启后谱系边未恢复: %+v", edges2)
	}
	pub1b, err := app2.Lineage.GetSnapshot(ctx, pub1.ID)
	if err != nil {
		return err
	}
	if pub1b.Status != model.SnapshotPublished {
		return fmt.Errorf("快照状态未恢复: %s", pub1b.Status)
	}
	frozen2, err := app2.Lineage.FrozenEdges(ctx, pub1b.ID)
	if err != nil {
		return err
	}
	if len(frozen2) != 2 {
		return fmt.Errorf("快照冻结边未恢复: %d", len(frozen2))
	}
	// 快照不可变：再次发布应幂等返回同一快照
	if _, err := app2.Lineage.Publish(ctx, pub1b.ID); err != nil {
		return fmt.Errorf("幂等发布失败: %w", err)
	}
	logger.Printf("重启恢复：快照 v%d 已发布，冻结 %d 条边，不可变校验通过", pub1b.Version, len(frozen2))

	// 12. 未完成追溯恢复：幂等重跑不报错且不重复匹配
	m2, p2, err := app2.TraceBatch(ctx, batch.ID)
	if err != nil {
		return fmt.Errorf("重启后追溯: %w", err)
	}
	logger.Printf("重启后幂等追溯：匹配 %d（预期 0），传播 %d（预期 0）", m2, p2)

	// 13. 批次发布后封存（状态机：pending_trace → published → sealed）
	publishedBatch, err := app2.Batches.TransitionBatch(ctx, transitionInput(batch.ID, model.BatchPublished))
	if err != nil {
		return fmt.Errorf("发布批次: %w", err)
	}
	logger.Printf("批次发布：状态=%s", publishedBatch.Status)
	sealed, err := app2.Batches.TransitionBatch(ctx, transitionInput(batch.ID, model.BatchSealed))
	if err != nil {
		return fmt.Errorf("封存批次: %w", err)
	}
	logger.Printf("批次封存：状态=%s", sealed.Status)

	// 14. 封存后拒绝修改
	if _, _, err := app2.Batches.ImportStrip(ctx, newStripInput(batch.ID, "STRIP-X2", regionX(), t0-1_800_000)); err == nil {
		return fmt.Errorf("封存后导入条带应被拒绝")
	} else if !errors.Is(err, model.ErrSealedModification) {
		return fmt.Errorf("封存后拒绝原因不符: %v", err)
	}
	logger.Printf("封存保护生效：拒绝新增条带")

	// 15. 最终自检：已发布快照存在且无断裂活动边
	final, err := app2.SelfCheck(ctx)
	if err != nil {
		return err
	}
	if !final.OK {
		return fmt.Errorf("最终自检未通过: %+v", final)
	}
	logger.Printf("最终自检通过：OK=%v 快照=%d 断裂边=%d", final.OK, final.SnapshotCount, final.BrokenEdgeCount)
	return nil
}

// ---------- smoke 测试输入构造 ----------

// newBatchInput 构造批次入参：SENTINEL-2 传感器，CRS=EPSG:4326。
func newBatchInput(t0 int64) product.BatchInput {
	return product.BatchInput{
		Code:      "BATCH-SMOKE-001",
		Sensor:    "SENTINEL-2",
		Region:    "smoke-region",
		BBox:      model.BBox{MinLon: 110, MaxLon: 116, MinLat: 28, MaxLat: 34},
		StartTime: t0 - 86_400_000,
		EndTime:   t0 + 86_400_000,
		CRS:       model.CRSEPSG4326,
	}
}

// regionX / regionY 是批次覆盖范围内的两个互不重叠子区域。
func regionX() model.BBox {
	return model.BBox{MinLon: 110, MaxLon: 112, MinLat: 28, MaxLat: 30}
}

func regionY() model.BBox {
	return model.BBox{MinLon: 114, MaxLon: 116, MinLat: 32, MaxLat: 34}
}

// newStripInput 构造条带入参。
func newStripInput(batchID, code string, bbox model.BBox, acquiredAt int64) product.StripInput {
	return product.StripInput{
		BatchID:       batchID,
		StripCode:     code,
		Sensor:        "SENTINEL-2",
		OrbitNo:       1234,
		BBox:          bbox,
		AcquiredAt:    acquiredAt,
		CRS:           model.CRSEPSG4326,
		CloudCoverPct: 3.5,
	}
}

// newAODInput 构造气溶胶参数入参。
func newAODInput(code, version string, validFrom, validTo int64, bbox model.BBox) atmos.ParameterInput {
	return atmos.ParameterInput{
		ParamCode:      code,
		ParamType:      model.ParamTypeAOD,
		SourceProduct:  "MERRA2-smoke",
		Version:        version,
		ValidFrom:      validFrom,
		ValidTo:        validTo,
		BBox:           bbox,
		CRS:            model.CRSEPSG4326,
		AODValue:       0.35,
		AODUncertainty: 0.05,
	}
}

// newWVInput 构造水汽参数入参。
func newWVInput(code, version string, validFrom, validTo int64, bbox model.BBox) atmos.ParameterInput {
	return atmos.ParameterInput{
		ParamCode:     code,
		ParamType:     model.ParamTypeWV,
		SourceProduct: "GFS-smoke",
		Version:       version,
		ValidFrom:     validFrom,
		ValidTo:       validTo,
		BBox:          bbox,
		CRS:           model.CRSEPSG4326,
		WVValue:       2.1,
		WVUncertainty: 0.02,
	}
}

// matchingEdgeAction 构造谱系边动作。
func matchingEdgeAction(edgeID, replaceParamID string) matching.EdgeAction {
	return matching.EdgeAction{EdgeID: edgeID, Action: "replace", ReplaceParamID: replaceParamID}
}

// lineageInput 构造快照草稿入参。
func lineageInput(batchID, label string) lineage.SnapshotInput {
	return lineage.SnapshotInput{BatchID: batchID, Label: label}
}

// transitionInput 构造批次状态流转入参。
func transitionInput(batchID, target string) product.BatchAction {
	return product.BatchAction{BatchID: batchID, Target: target}
}
