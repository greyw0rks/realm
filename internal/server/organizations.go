package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/greyw0rks/realm/internal/gnochain"
	"github.com/greyw0rks/realm/internal/guard"
	"github.com/jackc/pgx/v5"
)

type orgIdentity struct {
	gnochain.Snapshot
	wallet string
}

func (s *Server) orgIdentity(w http.ResponseWriter, r *http.Request) (orgIdentity, bool) {
	wallet := s.actor(w, r)
	if wallet == "" {
		return orgIdentity{}, false
	}
	point, err := s.Chain.Snapshot(r.Context())
	if err != nil {
		fail(w, http.StatusBadGateway, "could not confirm the current Gno network")
		return orgIdentity{}, false
	}
	return orgIdentity{point, wallet}, true
}

func (s *Server) organizations(w http.ResponseWriter, r *http.Request) {
	identity, ok := s.orgIdentity(w, r)
	if !ok {
		return
	}
	page, err := offset(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	var result json.RawMessage
	err = s.store.QueryRow(r.Context(), `
		SELECT COALESCE(jsonb_agg(record ORDER BY id), '[]'::jsonb) FROM (
			SELECT o.id, jsonb_build_object('id',o.id,'name',o.name,'owner',o.owner,
				'role',CASE WHEN o.owner=$2 THEN 'owner' ELSE m.role END) AS record
			FROM realm_organizations o LEFT JOIN realm_org_members m
				ON (m.anchor,m.org,m.wallet)=(o.anchor,o.id,$2)
			WHERE o.anchor=$1 AND (o.owner=$2 OR m.wallet IS NOT NULL) ORDER BY o.id LIMIT 20 OFFSET $3
		) visible`, identity.GenesisHash, identity.wallet, page).Scan(&result)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, result)
}

func (s *Server) organization(w http.ResponseWriter, r *http.Request) {
	id := readID(w, r)
	if id == "" {
		return
	}
	identity, ok := s.orgIdentity(w, r)
	if !ok {
		return
	}
	var result json.RawMessage
	err := s.store.QueryRow(r.Context(), `
		SELECT jsonb_build_object(
			'id',o.id,'name',o.name,'owner',o.owner,'role',CASE WHEN o.owner=$3 THEN 'owner' ELSE m.role END,
			'members',COALESCE((SELECT jsonb_agg(jsonb_build_object('wallet',wallet,'role',role) ORDER BY wallet)
				FROM realm_org_members WHERE anchor=$1 AND org=$2),'[]'::jsonb),
			'projects',COALESCE((SELECT jsonb_agg(project ORDER BY project) FROM realm_org_projects
				WHERE anchor=$1 AND org=$2),'[]'::jsonb),
			'audit',CASE WHEN o.owner=$3 OR m.role='admin' THEN COALESCE((
				SELECT jsonb_agg(jsonb_build_object('id',id,'actor',actor,'action',action,'subject',subject,'createdAt',created_at)
					ORDER BY id DESC) FROM (SELECT * FROM realm_org_audit WHERE anchor=$1 AND org=$2 ORDER BY id DESC LIMIT 30) recent
			),'[]'::jsonb) ELSE '[]'::jsonb END)
		FROM realm_organizations o LEFT JOIN realm_org_members m ON (m.anchor,m.org,m.wallet)=(o.anchor,o.id,$3)
		WHERE (o.anchor,o.id)=($1,$2) AND (o.owner=$3 OR m.wallet IS NOT NULL)`,
		identity.GenesisHash, id, identity.wallet).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "organization is unavailable to this wallet")
	} else if err != nil {
		s.internal(w, err)
	} else {
		writeJSON(w, result)
	}
}

func orgAudit(ctx context.Context, tx pgx.Tx, identity orgIdentity, id, action, subject string) error {
	_, err := tx.Exec(ctx, `INSERT INTO realm_org_audit(anchor,org,actor,action,subject) VALUES($1,$2,$3,$4,$5)`,
		identity.GenesisHash, id, identity.wallet, action, subject)
	return err
}

func (s *Server) createOrganization(w http.ResponseWriter, r *http.Request) {
	identity, ok := s.orgIdentity(w, r)
	if !ok {
		return
	}
	var input struct{ ID, Name string }
	if !readJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !idPattern.MatchString(input.ID) || len(input.Name) == 0 || len(input.Name) > 80 ||
		strings.ContainsFunc(input.Name, unicode.IsControl) {
		fail(w, http.StatusBadRequest, "provide an organization ID and a display name of up to 80 bytes")
		return
	}
	ctx := r.Context()
	tx, err := s.store.Begin(ctx)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `INSERT INTO realm_organizations(anchor,id,name,owner) VALUES($1,$2,$3,$4)
		ON CONFLICT DO NOTHING`, identity.GenesisHash, input.ID, input.Name, identity.wallet)
	if err != nil {
		s.internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, http.StatusConflict, "this organization ID is already registered")
		return
	}
	if err = orgAudit(ctx, tx, identity, input.ID, "created", ""); err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]string{"id": input.ID})
}

func (s *Server) lockOrgManager(w http.ResponseWriter, r *http.Request, tx pgx.Tx, identity orgIdentity, id string) (string, bool) {
	ctx := r.Context()
	var owner, role string
	err := tx.QueryRow(ctx, `SELECT owner FROM realm_organizations WHERE (anchor,id)=($1,$2) FOR UPDATE`,
		identity.GenesisHash, id).Scan(&owner)
	if err == nil {
		if owner == identity.wallet {
			return "owner", true
		}
		err = tx.QueryRow(ctx, `SELECT role FROM realm_org_members WHERE (anchor,org,wallet)=($1,$2,$3)`,
			identity.GenesisHash, id, identity.wallet).Scan(&role)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "organization is unavailable to this wallet")
	} else if err != nil {
		s.internal(w, err)
	} else if role != "admin" {
		fail(w, http.StatusForbidden, "organization management requires an owner or admin")
	} else {
		return role, true
	}
	return "", false
}

func (s *Server) issueOrgInvite(w http.ResponseWriter, r *http.Request) {
	id := readID(w, r)
	if id == "" {
		return
	}
	identity, ok := s.orgIdentity(w, r)
	if !ok {
		return
	}
	var input struct{ Wallet, Role string }
	if !readJSON(w, r, &input) {
		return
	}
	if !validAddress(input.Wallet) || (input.Role != "admin" && input.Role != "member") {
		fail(w, http.StatusBadRequest, "provide a Gno wallet and an admin or member role")
		return
	}
	ctx := r.Context()
	tx, err := s.store.Begin(ctx)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	role, ok := s.lockOrgManager(w, r, tx, identity, id)
	if !ok {
		return
	}
	if input.Role == "admin" && role != "owner" {
		fail(w, http.StatusForbidden, "only the organization owner invites admins")
		return
	}
	token, err := randomToken()
	if err != nil {
		s.internal(w, err)
		return
	}
	tag, err := tx.Exec(ctx, `INSERT INTO realm_org_invites(anchor,org,wallet,issuer,role,token_hash,expires_at)
		SELECT $1,$2,$3,$4,$5,$6,now() + interval '7 days'
		WHERE NOT EXISTS (SELECT 1 FROM realm_org_members WHERE (anchor,org,wallet)=($1,$2,$3))
		  AND $3 != (SELECT owner FROM realm_organizations WHERE (anchor,id)=($1,$2))
		ON CONFLICT (anchor,org,wallet) DO UPDATE SET issuer=$4,role=$5,token_hash=$6,expires_at=EXCLUDED.expires_at`,
		identity.GenesisHash, id, input.Wallet, identity.wallet, input.Role, guard.Digest([]byte(token)))
	if err != nil {
		s.internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, http.StatusConflict, "this wallet is already an organization member")
		return
	}
	if err = orgAudit(ctx, tx, identity, id, "invited "+input.Role, input.Wallet); err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]string{"token": token})
}

func (s *Server) acceptOrgInvite(w http.ResponseWriter, r *http.Request) {
	identity, ok := s.orgIdentity(w, r)
	if !ok {
		return
	}
	var input struct{ Token string }
	if !readJSON(w, r, &input) {
		return
	}
	if !digestPattern.MatchString(input.Token) {
		fail(w, http.StatusBadRequest, "provide the 64-character invitation code")
		return
	}
	ctx := r.Context()
	tx, err := s.store.Begin(ctx)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	digest := guard.Digest([]byte(input.Token))
	var id string
	err = tx.QueryRow(ctx, `SELECT o.id FROM realm_organizations o JOIN realm_org_invites i
		ON (o.anchor,o.id)=(i.anchor,i.org) WHERE i.anchor=$1 AND i.wallet=$2 AND i.token_hash=$3
		AND i.expires_at>now() FOR UPDATE OF o`, identity.GenesisHash, identity.wallet, digest).Scan(&id)
	if err == nil {
		var role string
		err = tx.QueryRow(ctx, `DELETE FROM realm_org_invites WHERE anchor=$1 AND wallet=$2 AND token_hash=$3 AND expires_at>now()
			RETURNING role`, identity.GenesisHash, identity.wallet, digest).Scan(&role)
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO realm_org_members(anchor,org,wallet,role) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`,
				identity.GenesisHash, id, identity.wallet, role)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "invitation is unavailable for this wallet")
		return
	}
	if err == nil {
		err = orgAudit(ctx, tx, identity, id, "joined", identity.wallet)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

func (s *Server) changeOrgMember(w http.ResponseWriter, r *http.Request) {
	id, wallet := readID(w, r), r.PathValue("wallet")
	if id == "" {
		return
	}
	if !validAddress(wallet) {
		fail(w, http.StatusBadRequest, "invalid Gno wallet")
		return
	}
	var input struct{ Role string }
	if !readJSON(w, r, &input) {
		return
	}
	if input.Role != "admin" && input.Role != "member" && input.Role != "remove" && input.Role != "owner" {
		fail(w, http.StatusBadRequest, "invalid member action")
		return
	}
	identity, ok := s.orgIdentity(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := s.store.Begin(ctx)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	manager, ok := s.lockOrgManager(w, r, tx, identity, id)
	if !ok {
		return
	}
	var old string
	err = tx.QueryRow(ctx, `SELECT role FROM realm_org_members WHERE (anchor,org,wallet)=($1,$2,$3)`,
		identity.GenesisHash, id, wallet).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "organization member is unavailable")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	if manager != "owner" && (old != "member" || input.Role != "remove") {
		fail(w, http.StatusForbidden, "only the owner can update roles or remove an admin")
		return
	}
	if input.Role == "owner" || input.Role == "remove" {
		_, err = tx.Exec(ctx, `DELETE FROM realm_org_members WHERE (anchor,org,wallet)=($1,$2,$3)`, identity.GenesisHash, id, wallet)
	} else {
		_, err = tx.Exec(ctx, `UPDATE realm_org_members SET role=$4 WHERE (anchor,org,wallet)=($1,$2,$3)`,
			identity.GenesisHash, id, wallet, input.Role)
	}
	if err == nil && input.Role == "owner" {
		_, err = tx.Exec(ctx, `UPDATE realm_organizations SET owner=$3 WHERE (anchor,id)=($1,$2)`, identity.GenesisHash, id, wallet)
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO realm_org_members(anchor,org,wallet,role) VALUES($1,$2,$3,'admin')`,
				identity.GenesisHash, id, identity.wallet)
		}
	}
	if err == nil && (input.Role == "remove" || input.Role == "member") {
		_, err = tx.Exec(ctx, `DELETE FROM realm_org_invites WHERE (anchor,org,issuer)=($1,$2,$3)`, identity.GenesisHash, id, wallet)
	}
	if err == nil {
		err = orgAudit(ctx, tx, identity, id, "member "+input.Role, wallet)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]bool{"updated": true})
}

func (s *Server) changeOrgProject(w http.ResponseWriter, r *http.Request) {
	id, project := readID(w, r), r.PathValue("project")
	if id == "" {
		return
	}
	var input struct{ Attached *bool }
	if !idPattern.MatchString(project) {
		fail(w, http.StatusBadRequest, "invalid project ID")
		return
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Attached == nil {
		fail(w, http.StatusBadRequest, "provide the attached state")
		return
	}
	identity, ok := s.orgIdentity(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if *input.Attached {
		var record *struct{ Owner string }
		if err := s.Chain.Eval(ctx, s.Config.Project, fmt.Sprintf("Read(%q)", project), identity.Height, &record); err != nil {
			fail(w, http.StatusBadGateway, "could not verify Gno project ownership")
			return
		}
		if record == nil || record.Owner != identity.wallet {
			fail(w, http.StatusForbidden, "attaching a project requires its Gno owner wallet")
			return
		}
	}
	tx, err := s.store.Begin(ctx)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if _, ok := s.lockOrgManager(w, r, tx, identity, id); !ok {
		return
	}
	action := "detached project"
	if *input.Attached {
		action = "attached project"
		tag, e := tx.Exec(ctx, `INSERT INTO realm_org_projects(anchor,org,project) VALUES($1,$2,$3)
			ON CONFLICT (anchor,project) DO UPDATE SET org=EXCLUDED.org WHERE realm_org_projects.org=EXCLUDED.org`,
			identity.GenesisHash, id, project)
		err = e
		if err == nil && tag.RowsAffected() == 0 {
			fail(w, http.StatusConflict, "this project belongs to another organization")
			return
		}
	} else {
		_, err = tx.Exec(ctx, `DELETE FROM realm_org_projects WHERE (anchor,org,project)=($1,$2,$3)`, identity.GenesisHash, id, project)
	}
	if err == nil {
		err = orgAudit(ctx, tx, identity, id, action, project)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]bool{"attached": *input.Attached})
}
