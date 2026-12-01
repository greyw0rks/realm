package starter

import (
	"testing"

	"gno.land/p/realm/delegation/v1"
	"gno.land/p/realm/timelock/v1"
)

func TestDelegatedAction(t *testing.T) {
	wallet := address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")
	grant, _ := delegation.New(wallet, "approve-task", 2, 100, 130)
	window, _ := timelock.Schedule(100, 10, 20)
	action := Action{Grant: grant, Window: window}
	if _, ok := action.Use(wallet, 2, 109); ok {
		t.Fatal("activity opened too early")
	}
	updated, ok := action.Use(wallet, 2, 110)
	if !ok {
		t.Fatal("wallet could not use its allowance")
	}
	if _, ok := updated.Use(wallet, 1, 111); ok {
		t.Fatal("wallet reused consumed allowance")
	}
}
