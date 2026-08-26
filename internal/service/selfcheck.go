package service

import (
	"context"

	"task271-atmolineage/internal/model"
)

// SelfCheck 执行全库自检，输出模型.SelfCheckReport。
// 判定规则：存在已发布快照且无断裂活动边（complete/confirmed
// 集合中不含 broken）即为 OK。用于 /api/selfcheck 与 --smoke-test
// 末尾断言。
func (a *App) SelfCheck(ctx context.Context) (*model.SelfCheckReport, error) {
	st, err := a.stats.Counts()
	if err != nil {
		return nil, err
	}
	rep := &model.SelfCheckReport{
		BatchCount:             st.Batches,
		StripCount:             st.Strips,
		ParamCount:             st.Parameters,
		EdgeCount:              st.Edges,
		BrokenEdgeCount:        st.BrokenEdges,
		ConfirmedEdgeCount:     st.ConfirmedEdges,
		SnapshotCount:          st.Snapshots,
		PublishedSnapshotCount: st.PublishedSnapshots,
	}
	rep.IssueCount = rep.BrokenEdgeCount
	rep.OK = rep.PublishedSnapshotCount > 0 && rep.BrokenEdgeCount == 0
	return rep, nil
}
