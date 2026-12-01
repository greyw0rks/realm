package server

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/greyw0rks/realm/internal/guard"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ *pgxpool.Pool }

//go:embed release_schema.sql
var releaseSchema string

func OpenStore(ctx context.Context, databaseURL string) (Store, error) {
	if databaseURL == "" {
		return Store{}, errors.New("REALM_DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return Store{}, err
	}
	if err = migrateStore(ctx, pool); err != nil {
		pool.Close()
		return Store{}, fmt.Errorf("initialize Realm schema: %w", err)
	}
	return Store{pool}, nil
}

func migrateStore(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(84320)`); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS realm_artifacts (
			kind text NOT NULL, hash text NOT NULL, body bytea NOT NULL,
			created_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (kind, hash)
		);
		CREATE TABLE IF NOT EXISTS realm_private_reports (
			wallet text NOT NULL, hash text NOT NULL, target text NOT NULL, body bytea NOT NULL,
			created_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (wallet, hash)
		);
		CREATE INDEX IF NOT EXISTS realm_private_reports_recent ON realm_private_reports (wallet, created_at DESC, hash);
		CREATE TABLE IF NOT EXISTS realm_sessions (
			token_hash text PRIMARY KEY, address text NOT NULL,
			expires_at timestamptz NOT NULL
		);
		CREATE TABLE IF NOT EXISTS realm_challenges (
			nonce text PRIMARY KEY, address text NOT NULL,
			expires_at timestamptz NOT NULL
		);
		CREATE INDEX IF NOT EXISTS realm_challenges_expiry ON realm_challenges (expires_at);
		CREATE TABLE IF NOT EXISTS realm_monitors (
			anchor text NOT NULL, project text NOT NULL, target text NOT NULL, baseline text NOT NULL,
			last_status text NOT NULL DEFAULT 'pending', changed jsonb,
			last_checked timestamptz NOT NULL DEFAULT 'epoch',
			PRIMARY KEY(anchor, project, target)
		);
		CREATE TABLE IF NOT EXISTS realm_tasks (
			anchor text NOT NULL, project text NOT NULL, id text NOT NULL,
			title text NOT NULL, description text NOT NULL, assignee text NOT NULL,
			stage text NOT NULL DEFAULT 'todo' CHECK (stage IN ('todo','working','review','done')),
			version bigint NOT NULL DEFAULT 1, created_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (anchor,project,id)
		);
		CREATE TABLE IF NOT EXISTS realm_event_cursor (
			anchor text PRIMARY KEY, first_height bigint NOT NULL, height bigint NOT NULL
		);
		CREATE TABLE IF NOT EXISTS realm_events (
			anchor text NOT NULL, height bigint NOT NULL, tx integer NOT NULL, ordinal integer NOT NULL,
			kind text NOT NULL, attributes jsonb NOT NULL, PRIMARY KEY (anchor,height,tx,ordinal)
		);
	`+releaseSchema)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s Store) saveArtifact(ctx context.Context, kind string, body []byte) (string, error) {
	hash := guard.Digest(body)
	_, err := s.Exec(ctx, `INSERT INTO realm_artifacts(kind, hash, body) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, kind, hash, body)
	return hash, err
}

func (s Store) artifact(ctx context.Context, kind, hash string) ([]byte, error) {
	var body []byte
	err := s.QueryRow(ctx, `SELECT body FROM realm_artifacts WHERE kind=$1 AND hash=$2`, kind, hash).Scan(&body)
	return body, err
}

func randomToken() (string, error) {
	var entropy [32]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(entropy[:]), nil
}

func (s Store) mintChallenge(ctx context.Context, address string) (string, error) {
	nonce, err := randomToken()
	if err != nil {
		return "", err
	}
	_, err = s.Exec(ctx, `DELETE FROM realm_challenges WHERE expires_at <= now()`)
	if err != nil {
		return "", err
	}
	// The live challenge cap bounds storage and signing work across replicas.
	// The lock serializes the cap check with competing challenge requests.
	tx, err := s.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(84321)`); err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO realm_challenges(nonce, address, expires_at)
		SELECT $1,$2,now() + interval '5 minutes'
		WHERE (SELECT count(*) FROM realm_challenges) < 500
		  AND (SELECT count(*) FROM realm_challenges WHERE address=$2) < 12
	`, nonce, address)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", errChallengeLimit
	}
	return nonce, tx.Commit(ctx)
}

var errChallengeLimit = errors.New("too many active wallet challenges")

func (s Store) challenge(ctx context.Context, nonce string) (string, error) {
	var address string
	err := s.QueryRow(ctx, `SELECT address FROM realm_challenges WHERE nonce=$1 AND expires_at > now()`, nonce).Scan(&address)
	return address, err
}

func (s Store) startSession(ctx context.Context, nonce, address string) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	tx, err := s.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `DELETE FROM realm_challenges WHERE nonce=$1 AND address=$2 AND expires_at > now()`, nonce, address)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", pgx.ErrNoRows
	}
	if _, err := tx.Exec(ctx, `DELETE FROM realm_sessions WHERE expires_at <= now()`); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO realm_sessions VALUES($1,$2,$3)`, guard.Digest([]byte(token)), address, time.Now().Add(sessionDuration)); err != nil {
		return "", err
	}
	return token, tx.Commit(ctx)
}
