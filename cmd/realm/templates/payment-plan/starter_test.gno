package starter

import (
	"testing"

	"gno.land/p/realm/treasury/v1"
)

func TestPlan(t *testing.T) {
	budget, _ := treasury.NewBudget(10, 60, 100)
	updated, shares, ok := Plan(budget, 100, 7, []int64{2, 1})
	if !ok || len(shares) != 2 || shares[0]+shares[1] != 7 || updated.Remaining(100) != 3 {
		t.Fatal("incorrect budget or payment shares")
	}
	if unchanged, _, ok := Plan(updated, 100, 3, []int64{0}); ok || unchanged.Remaining(100) != 3 {
		t.Fatal("invalid weights changed the budget")
	}
}
