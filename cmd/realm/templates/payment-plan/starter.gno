package starter

import (
	"gno.land/p/realm/payments/v1"
	"gno.land/p/realm/treasury/v1"
)

// Plan returns shares and the updated budget. A stateful consumer should write
// the budget and execute all transfers in one transaction after authorization.
func Plan(budget treasury.Budget, now, amount int64, weights []int64) (treasury.Budget, []int64, bool) {
	updated, ok := budget.Spend(now, amount)
	if !ok {
		return budget, nil, false
	}
	shares, ok := payments.Split(amount, weights)
	if !ok {
		return budget, nil, false
	}
	return updated, shares, true
}
