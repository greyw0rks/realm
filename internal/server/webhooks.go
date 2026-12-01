package server

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Server) hookAccess(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	project := readID(w, r)
	if project == "" {
		return "", "", false
	}
	anchor, _, role, ok := s.taskAccess(w, r, project)
	if !ok {
		return "", "", false
	}
	if !maintainer(role) {
		fail(w, http.StatusForbidden, "integration settings require a project maintainer")
		return "", "", false
	}
	return anchor, project, true
}

func (s *Server) projectWebhooks(w http.ResponseWriter, r *http.Request) {
	anchor, project, ok := s.hookAccess(w, r)
	if !ok {
		return
	}
	var data json.RawMessage
	err := s.store.QueryRow(r.Context(), `
		SELECT COALESCE(jsonb_agg(record ORDER BY created_at DESC),'[]'::jsonb) FROM (
			SELECT h.created_at,jsonb_build_object('id',h.id,'url',h.url,'revoked',h.revoked_at IS NOT NULL,
			'deliveries',COALESCE((SELECT jsonb_agg(record ORDER BY id DESC) FROM (
				SELECT id,jsonb_build_object('id',id::text,'kind',kind,
					'status',CASE WHEN h.revoked_at IS NOT NULL AND status='pending' THEN 'revoked' ELSE status END,
					'attempts',attempts,'httpStatus',http_status) AS record FROM realm_webhook_deliveries
				WHERE anchor=h.anchor AND hook=h.id ORDER BY id DESC LIMIT 10
			) recent),'[]'::jsonb)) AS record FROM realm_webhooks h
			WHERE h.anchor=$1 AND h.project=$2 ORDER BY h.created_at DESC LIMIT 25
		) hooks`, anchor, project).Scan(&data)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, data)
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	anchor, project, ok := s.hookAccess(w, r)
	if !ok {
		return
	}
	if s.hooks == nil {
		fail(w, http.StatusServiceUnavailable, "webhook signing is unavailable")
		return
	}
	var input struct{ URL string }
	if !readJSON(w, r, &input) {
		return
	}
	target, err := callbackURL(strings.TrimSpace(input.URL))
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := randomToken()
	if err != nil {
		s.internal(w, err)
		return
	}
	point, err := s.Chain.Snapshot(r.Context())
	if err != nil || point.GenesisHash != anchor {
		fail(w, http.StatusBadGateway, "could not identify the current chain height")
		return
	}
	_, err = s.store.Exec(r.Context(), `INSERT INTO realm_webhooks(anchor,id,project,url,start_height)
		VALUES($1,$2,$3,$4,$5)`, anchor, id, project, target.String(), point.Height+1)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]string{"id": id, "signingKey": hex.EncodeToString(s.hooks.signingKey(anchor, id))})
}

func (s *Server) revokeWebhook(w http.ResponseWriter, r *http.Request) {
	anchor, project, ok := s.hookAccess(w, r)
	if !ok {
		return
	}
	id := r.PathValue("hook")
	if !digestPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "invalid webhook ID")
		return
	}
	if !readJSON(w, r, &struct{}{}) {
		return
	}
	tag, err := s.store.Exec(r.Context(), `WITH revoked AS (
		UPDATE realm_webhooks SET revoked_at=now() WHERE (anchor,id,project)=($1,$2,$3) AND revoked_at IS NULL RETURNING id
	) UPDATE realm_webhook_deliveries SET status='revoked' WHERE anchor=$1 AND hook IN (SELECT id FROM revoked) AND status='pending'`,
		anchor, id, project)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]int64{"cancelledDeliveries": tag.RowsAffected()})
}

func (s *Server) enqueueProjectHook(ctx context.Context, tx pgx.Tx, anchor string, event eventRecord) error {
	project, bounty := event.Attributes["project"], event.Attributes["bounty"]
	if bounty != "" {
		if event.Kind == "BountyFunded" && idPattern.MatchString(project) {
			if _, err := tx.Exec(ctx, `INSERT INTO realm_event_bounties(anchor,bounty,project) VALUES($1,$2,$3)
				ON CONFLICT DO NOTHING`, anchor, bounty, project); err != nil {
				return err
			}
		} else if project == "" {
			err := tx.QueryRow(ctx, `SELECT project FROM realm_event_bounties WHERE (anchor,bounty)=($1,$2)
				UNION ALL SELECT attributes->>'project' FROM realm_events WHERE anchor=$1 AND kind='BountyFunded'
				AND attributes->>'bounty'=$2 LIMIT 1`,
				anchor, bounty).Scan(&project)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
	}
	if !idPattern.MatchString(project) {
		return nil
	}
	body, err := json.Marshal(struct {
		ChainID string `json:"chainId"`
		Anchor  string `json:"anchor"`
		Project string `json:"project"`
		eventRecord
	}{s.Config.ChainID, anchor, project, event})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO realm_webhook_deliveries(anchor,hook,height,tx,ordinal,kind,body)
		SELECT anchor,id,$3,$4,$5,$6,$7 FROM realm_webhooks
		WHERE anchor=$1 AND project=$2 AND revoked_at IS NULL AND start_height<=$3 ON CONFLICT DO NOTHING`,
		anchor, project, event.Height, event.Tx, event.Index, event.Kind, body)
	return err
}

type hookDelivery struct {
	id                int64
	anchor, hook, url string
	body              []byte
	attempt           int
}

func (s *Server) deliverProjectHooks(ctx context.Context, anchor string) {
	if s.hooks == nil || anchor == "" {
		return
	}
	for range 8 {
		if ctx.Err() != nil {
			break
		}
		var job hookDelivery
		err := s.store.QueryRow(ctx, `WITH next AS (
			SELECT d.id,h.url FROM realm_webhook_deliveries d JOIN realm_webhooks h ON (h.anchor,h.id)=(d.anchor,d.hook)
			WHERE d.anchor=$1 AND d.status='pending' AND d.available_at<=now()
			AND h.revoked_at IS NULL ORDER BY d.available_at,d.id LIMIT 1 FOR UPDATE OF d SKIP LOCKED
		) UPDATE realm_webhook_deliveries d SET attempts=attempts+1,available_at=now()+interval '1 minute'
		FROM next WHERE d.id=next.id RETURNING d.id,d.anchor,d.hook,next.url,d.body,d.attempts`, anchor).
			Scan(&job.id, &job.anchor, &job.hook, &job.url, &job.body, &job.attempt)
		if errors.Is(err, pgx.ErrNoRows) {
			return
		}
		if err != nil {
			slog.Warn("could not claim webhook delivery", "error", err)
			return
		}
		code, status := 0, "failed"
		if job.attempt <= 6 {
			code = s.hooks.send(ctx, job)
			if code >= 200 && code < 300 {
				status = "sent"
			} else if job.attempt < 6 {
				status = "pending"
			}
		}
		retry := time.Duration(10*(1<<min(job.attempt, 6))) * time.Second
		if _, err := s.store.Exec(ctx, `UPDATE realm_webhook_deliveries SET status=$3,http_status=NULLIF($4,0),available_at=$5
			WHERE id=$1 AND attempts=$2 AND status='pending'`, job.id, job.attempt, status, code, time.Now().Add(retry)); err != nil {
			slog.Warn("could not record webhook delivery", "error", err)
		}
	}
}
