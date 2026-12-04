package model

// AuditStatus 创意审核状态机（FR-P03 / BR-08）。
type AuditStatus string

const (
	AuditPendingMachine AuditStatus = "PENDING_MACHINE"
	AuditPendingManual  AuditStatus = "PENDING_MANUAL"
	AuditLive           AuditStatus = "LIVE"
	AuditRejected       AuditStatus = "REJECTED"
)

var auditAllowed = map[AuditStatus]map[AuditStatus]bool{
	AuditPendingMachine: {AuditPendingManual: true, AuditLive: true},
	AuditPendingManual:  {AuditLive: true, AuditRejected: true},
	AuditRejected:       {AuditPendingMachine: true}, // 驳回后修改重提必须重走全流程
	AuditLive:           {},
}

// TransitionAudit 校验创意审核状态迁移；非法迁移返回 ErrIllegalTransition。
func TransitionAudit(from, to AuditStatus) error {
	if !auditAllowed[from][to] {
		return ErrIllegalTransition
	}
	return nil
}
