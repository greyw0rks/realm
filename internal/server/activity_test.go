package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/greyw0rks/realm/internal/gnochain"
)

func TestBlockEventsFiltersUnrelatedApplicationEvents(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/block_results" || r.URL.Query().Get("height") != "7" {
			t.Error("unexpected RPC request")
		}
		fmt.Fprint(w, `{"result":{"height":"7","results":{"deliver_tx":[
			{"ResponseBase":{"Error":null,"Events":[
				{"@type":"/bank.TransferEvent","from":"g1example"},
				{"@type":"/tm.Event","type":"BountySettled","pkg_path":"gno.land/r/realm/bounties/v1","attrs":[{"key":"payout","value":"1000000"}]},
				{"@type":"/tm.Event","type":"BountySettled","pkg_path":"gno.land/r/another/bounties/v1"}
			]}},
			{"ResponseBase":{"Error":{"reason":"transaction rejected"},"Events":[
				{"@type":"/tm.Event","type":"BountySettled","pkg_path":"gno.land/r/realm/bounties/v1"}
			]}}
		]}}}`)
	}))
	defer upstream.Close()
	app := Server{Config: Config{RPC: upstream.URL, Bounties: gnochain.Bounties}, client: upstream.Client()}
	rows, err := app.blockEvents(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Index != 1 || rows[0].Kind != "BountySettled" || rows[0].Attributes["payout"] != "1000000" {
		t.Fatalf("unexpected indexed events: %+v", rows)
	}
}
