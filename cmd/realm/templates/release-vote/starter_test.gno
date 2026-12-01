package starter

import (
	"strings"
	"testing"

	"gno.land/p/realm/registry/v1"
)

func TestAdvance(t *testing.T) {
	wallet := address("g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5")
	previous, next := strings.Repeat("a", 64), strings.Repeat("b", 64)
	head, _ := registry.New("release", wallet, previous)
	if _, ok := Advance(head, wallet, previous, next, 10, 2, 1, 1); ok {
		t.Fatal("release advanced without quorum")
	}
	if _, ok := Advance(head, wallet, next, previous, 10, 6, 1, 1); ok {
		t.Fatal("release advanced from a stale digest")
	}
	if _, ok := Advance(head, wallet, previous, next, 10, 6, 1, 1); !ok {
		t.Fatal("release did not advance after approval")
	}
}
