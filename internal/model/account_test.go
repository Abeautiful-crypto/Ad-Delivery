package model

import (
	"errors"
	"testing"
)

func TestAccountStateMachine(t *testing.T) {
	cases := []struct {
		name string
		from AccountStatus
		to   AccountStatus
		want bool
	}{
		{"submit to review", AccountPendingSubmit, AccountPendingReview, true},
		{"review to normal", AccountPendingReview, AccountNormal, true},
		{"review to rejected", AccountPendingReview, AccountRejected, true},
		{"normal to frozen", AccountNormal, AccountFrozen, true},
		{"frozen to normal", AccountFrozen, AccountNormal, true},
		{"submit directly to normal", AccountPendingSubmit, AccountNormal, false},
		{"rejected to normal", AccountRejected, AccountNormal, false},
		{"normal to review", AccountNormal, AccountPendingReview, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := TransitionAccount(tc.from, tc.to)
			if tc.want && err != nil {
				t.Fatalf("transition %s->%s rejected: %v", tc.from, tc.to, err)
			}
			if !tc.want {
				if err == nil {
					t.Fatalf("transition %s->%s should be rejected", tc.from, tc.to)
				}
				if !errors.Is(err, ErrIllegalTransition) {
					t.Fatalf("error = %v, want ErrIllegalTransition", err)
				}
			}
		})
	}
}
