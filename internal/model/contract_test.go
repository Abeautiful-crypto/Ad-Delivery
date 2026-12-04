package model

import (
	"errors"
	"testing"
)

func TestContractStateMachine(t *testing.T) {
	cases := []struct {
		name string
		from ContractStatus
		to   ContractStatus
		ok   bool
	}{
		{"pending to executing", ContractPendingConfirm, ContractExecuting, true},
		{"pending to rejected", ContractPendingConfirm, ContractRejected, true},
		{"executing to completed", ContractExecuting, ContractCompleted, true},
		{"executing to pending", ContractExecuting, ContractPendingConfirm, false},
		{"pending directly to completed", ContractPendingConfirm, ContractCompleted, false},
		{"rejected to executing", ContractRejected, ContractExecuting, false},
		{"completed to executing", ContractCompleted, ContractExecuting, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := TransitionContract(tc.from, tc.to)
			if tc.ok && err != nil {
				t.Fatalf("transition %s->%s rejected: %v", tc.from, tc.to, err)
			}
			if !tc.ok && !errors.Is(err, ErrIllegalTransition) {
				t.Fatalf("error = %v, want ErrIllegalTransition", err)
			}
		})
	}
}
