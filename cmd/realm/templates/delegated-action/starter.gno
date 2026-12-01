package starter

import (
	"gno.land/p/realm/delegation/v1"
	"gno.land/p/realm/timelock/v1"
)

type Action struct {
	Grant  delegation.Grant
	Window timelock.Window
}

// Use accepts a caller authenticated by the consumer realm's transaction handler.
func (a Action) Use(caller address, amount, now int64) (Action, bool) {
	if !a.Window.Ready(now) {
		return a, false
	}
	grant, ok := a.Grant.Spend(caller, "approve-task", amount, now)
	if ok {
		a.Grant = grant
	}
	return a, ok
}
