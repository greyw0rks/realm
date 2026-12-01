package starter

import (
	"gno.land/p/realm/governance/v1"
	"gno.land/p/realm/registry/v1"
)

// Advance expects authenticated issuer identity and a closed ballot snapshot
// from the consuming realm.
func Advance(head registry.Entry, issuer address, digest, next string, voters, yes, no, abstain int64) (registry.Entry, bool) {
	if !governance.Passes(voters, yes, no, abstain, 5000, 6700) {
		return head, false
	}
	return head.Append(issuer, digest, next)
}
