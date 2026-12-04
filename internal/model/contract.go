package model

// ContractStatus 合约状态机（AC-13 / 铁律 3、4）。
type ContractStatus string

const (
	ContractPendingConfirm ContractStatus = "PENDING_CONFIRM"
	ContractExecuting      ContractStatus = "EXECUTING"
	ContractCompleted      ContractStatus = "COMPLETED"
	ContractRejected       ContractStatus = "REJECTED"
)

var contractAllowed = map[ContractStatus]map[ContractStatus]bool{
	ContractPendingConfirm: {ContractExecuting: true, ContractRejected: true},
	ContractExecuting:      {ContractCompleted: true},
	ContractCompleted:      {},
	ContractRejected:       {},
}

// TransitionContract 校验合约状态迁移；非法迁移返回 ErrIllegalTransition。
func TransitionContract(from, to ContractStatus) error {
	if !contractAllowed[from][to] {
		return ErrIllegalTransition
	}
	return nil
}
