// Package model 集中放置状态机与枚举常量。
package model

import "errors"

// AccountStatus 账户/媒体准入状态。
type AccountStatus string

const (
	AccountPendingSubmit AccountStatus = "PENDING_SUBMIT"
	AccountPendingReview AccountStatus = "PENDING_REVIEW"
	AccountNormal        AccountStatus = "NORMAL"
	AccountFrozen        AccountStatus = "FROZEN"
	AccountRejected      AccountStatus = "REJECTED"
)

// ErrIllegalTransition 表示状态机非法迁移。
var ErrIllegalTransition = errors.New("illegal state transition")

var accountAllowed = map[AccountStatus]map[AccountStatus]bool{
	AccountPendingSubmit: {AccountPendingReview: true},
	AccountPendingReview: {AccountNormal: true, AccountRejected: true},
	AccountNormal:        {AccountFrozen: true},
	AccountFrozen:        {AccountNormal: true},
	AccountRejected:      {},
}

// TransitionAccount 校验账户状态迁移是否合法（对应需求 §5.5 的账户/媒体准入状态机）。
func TransitionAccount(from, to AccountStatus) error {
	if !accountAllowed[from][to] {
		return ErrIllegalTransition
	}
	return nil
}
