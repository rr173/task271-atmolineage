package model

// MatchResult 是时空匹配的一次输出：为一条条带选定最优参数边，
// 并附带匹配依据与诊断信息。由 matching 包产生，供 service 编排层
// 落库与传播。
type MatchResult struct {
	Edge       *LineageEdge `json:"edge"`
	Selected   bool         `json:"selected"`
	StaleCount int          `json:"stale_count"` // 被淘汰的候选数
	Reason     string       `json:"reason"`      // 匹配依据摘要
}

// PropagationInput 是不确定性传播的输入聚合。
type PropagationInput struct {
	StripID string         `json:"strip_id"`
	Edges   []*LineageEdge `json:"edges"`
}

// PropagationOutput 是传播输出：按条带汇总的误差项与总不确定度。
type PropagationOutput struct {
	StripID    string             `json:"strip_id"`
	Items      []*UncertaintyItem `json:"items"`
	Total      float64            `json:"total_uncertainty"`
	Breakdowns []Breakdown        `json:"breakdowns"`
}

// SelfCheckReport 是服务自检的输出，汇总批次、边、断裂链与快照状态。
type SelfCheckReport struct {
	BatchCount             int  `json:"batch_count"`
	StripCount             int  `json:"strip_count"`
	ParamCount             int  `json:"param_count"`
	EdgeCount              int  `json:"edge_count"`
	BrokenEdgeCount        int  `json:"broken_edge_count"`
	ConfirmedEdgeCount     int  `json:"confirmed_edge_count"`
	SnapshotCount          int  `json:"snapshot_count"`
	PublishedSnapshotCount int  `json:"published_snapshot_count"`
	IssueCount             int  `json:"issue_count"`
	OK                     bool `json:"ok"`
}
