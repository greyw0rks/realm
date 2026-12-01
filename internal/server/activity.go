package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type eventRecord struct {
	Height     int64             `json:"height"`
	Tx         int               `json:"tx"`
	Index      int               `json:"index"`
	Kind       string            `json:"kind"`
	Attributes map[string]string `json:"attributes"`
}

func (s *Server) RunActivityIndex(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		run, done := context.WithTimeout(ctx, 15*time.Second)
		if err := s.indexBatch(run); err != nil && ctx.Err() == nil {
			slog.Warn("activity index retry", "error", err)
		}
		done()
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

func (s *Server) indexBatch(ctx context.Context) error {
	point, err := s.Chain.Snapshot(ctx)
	if err != nil {
		return err
	}
	earliest := s.Chain.AnchorHeight
	_, err = s.store.Exec(ctx, `INSERT INTO realm_event_cursor(anchor,first_height,height)
		VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, point.GenesisHash, earliest, earliest-1)
	if err != nil {
		return err
	}
	var cursor int64
	if err := s.store.QueryRow(ctx, `SELECT height FROM realm_event_cursor WHERE anchor=$1`, point.GenesisHash).Scan(&cursor); err != nil {
		return err
	}
	target := min(point.Height, cursor+256)
	if target <= cursor {
		return nil
	}
	events := make([]eventRecord, 0)
	end := cursor
	fetch, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	var fetchErr error
fetchBlocks:
	for page := cursor + 1; page <= target; page += 20 {
		last := min(page+19, target)
		nonempty := s.nonemptyBlocks(fetch, page, last)
		for first := page; first <= last; first += 6 {
			count := int(min(6, last-first+1))
			results := make([][]eventRecord, count)
			errs := make([]error, count)
			var wait sync.WaitGroup
			for i := range count {
				height := first + int64(i)
				if nonempty != nil && !nonempty[height] {
					continue
				}
				wait.Go(func() { results[i], errs[i] = s.blockEvents(fetch, height) })
			}
			wait.Wait()
			for i, rows := range results {
				if errs[i] != nil {
					fetchErr = errs[i]
					break fetchBlocks
				}
				events = append(events, rows...)
				end = first + int64(i)
			}
		}
	}
	if end == cursor {
		return fetchErr
	}
	// Recheck chain identity to keep records from a reset local node from
	// entering the previous chain instance's event stream.
	current, err := s.Chain.Snapshot(ctx)
	if err != nil || current.GenesisHash != point.GenesisHash {
		return errors.New("chain changed during event indexing")
	}
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE realm_event_cursor SET height=$1 WHERE anchor=$2 AND height=$3`, end, point.GenesisHash, cursor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	for _, event := range events {
		_, err := tx.Exec(ctx, `INSERT INTO realm_events(anchor,height,tx,ordinal,kind,attributes)
			VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, point.GenesisHash, event.Height, event.Tx, event.Index, event.Kind, event.Attributes)
		if err != nil {
			return err
		}
		if err = s.enqueueProjectHook(ctx, tx, point.GenesisHash, event); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// A complete metadata page identifies heights that need transaction results.
// Read the results directly if the RPC cannot provide the entire range.
func (s *Server) nonemptyBlocks(ctx context.Context, first, last int64) map[int64]bool {
	data, err := s.Chain.RPC.BlockchainInfo(ctx, first, last)
	if err != nil || data == nil || int64(len(data.BlockMetas)) != last-first+1 {
		return nil
	}
	heights := make(map[int64]bool, len(data.BlockMetas))
	for _, meta := range data.BlockMetas {
		if meta == nil || meta.Header.Height < first || meta.Header.Height > last || meta.Header.NumTxs < 0 {
			return nil
		}
		heights[meta.Header.Height] = meta.Header.NumTxs > 0
	}
	if len(heights) != len(data.BlockMetas) {
		return nil
	}
	return heights
}

// Read the public RPC shape directly so unrelated event types can be skipped
// even when they are registered by modules our API does not import.
func (s *Server) blockEvents(ctx context.Context, height int64) ([]eventRecord, error) {
	endpoint := strings.TrimSuffix(s.Config.RPC, "/") + "/block_results?height=" + strconv.FormatInt(height, 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("block results returned HTTP %d for %d", res.StatusCode, height)
	}
	var envelope struct {
		Result struct {
			Height  int64 `json:"height,string"`
			Results *struct {
				Deliveries []struct {
					Base struct {
						Error  json.RawMessage
						Events []struct {
							Encoding   string                        `json:"@type"`
							Kind       string                        `json:"type"`
							Path       string                        `json:"pkg_path"`
							Attributes []struct{ Key, Value string } `json:"attrs"`
						}
					} `json:"ResponseBase"`
				} `json:"deliver_tx"`
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&envelope); err != nil {
		return nil, err
	}
	if envelope.Result.Results == nil || envelope.Result.Height != height {
		return nil, fmt.Errorf("RPC did not return results for block %d", height)
	}
	var events []eventRecord
	for ti, delivery := range envelope.Result.Results.Deliveries {
		if len(delivery.Base.Error) > 0 && string(delivery.Base.Error) != "null" {
			continue
		}
		for ei, event := range delivery.Base.Events {
			if event.Encoding != "/tm.Event" || !s.realmEvent(event.Path) {
				continue
			}
			attrs := make(map[string]string, len(event.Attributes))
			for _, attr := range event.Attributes {
				attrs[attr.Key] = attr.Value
			}
			events = append(events, eventRecord{height, ti, ei, event.Kind, attrs})
		}
	}
	return events, nil
}

func (s *Server) realmEvent(path string) bool {
	return path != "" && (path == s.Config.Project || path == s.Config.Verify || path == s.Config.Bounties ||
		path == s.Config.Governance || path == s.Config.Treasury)
}

func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	point, err := s.Chain.Snapshot(ctx)
	if err != nil {
		fail(w, http.StatusBadGateway, "configured chain is unavailable")
		return
	}
	first, height := s.Chain.AnchorHeight, s.Chain.AnchorHeight-1
	err = s.store.QueryRow(ctx, `SELECT first_height,height FROM realm_event_cursor WHERE anchor=$1`, point.GenesisHash).Scan(&first, &height)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.internal(w, err)
		return
	}
	rows, err := s.store.Query(ctx, `SELECT height,tx,ordinal,kind,attributes FROM realm_events
		WHERE anchor=$1 AND height <= $2 ORDER BY height DESC,tx DESC,ordinal DESC LIMIT 30`, point.GenesisHash, height)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer rows.Close()
	items := []eventRecord{}
	for rows.Next() {
		var event eventRecord
		if err := rows.Scan(&event.Height, &event.Tx, &event.Index, &event.Kind, &event.Attributes); err != nil {
			s.internal(w, err)
			return
		}
		items = append(items, event)
	}
	if err := rows.Err(); err != nil {
		s.internal(w, err)
		return
	}
	rows.Close()
	counts, err := s.store.Query(ctx, `SELECT kind,count(*) FROM realm_events
		WHERE anchor=$1 AND height <= $2 GROUP BY kind`, point.GenesisHash, height)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer counts.Close()
	totals := map[string]int64{}
	for counts.Next() {
		var kind string
		var count int64
		if err := counts.Scan(&kind, &count); err != nil {
			s.internal(w, err)
			return
		}
		totals[kind] = count
	}
	if err := counts.Err(); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]any{"events": items, "fromHeight": first, "indexedHeight": height, "head": point.Height, "counts": totals})
}
