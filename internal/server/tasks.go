package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

type task struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Assignee    string `json:"assignee"`
	Stage       string `json:"stage"`
	Version     int64  `json:"version"`
}

func (s *Server) taskAccess(w http.ResponseWriter, r *http.Request, project string) (string, string, string, bool) {
	actor := s.actor(w, r)
	if actor == "" {
		return "", "", "", false
	}
	ctx := r.Context()
	point, err := s.Chain.Snapshot(ctx)
	var role string
	var record *struct{ ID string }
	if err == nil {
		err = s.Chain.Eval(ctx, s.Config.Project, fmt.Sprintf("Read(%q)", project), point.Height, &record)
	}
	if err != nil {
		fail(w, http.StatusBadGateway, "could not check project access on Gno")
		return "", "", "", false
	}
	if record == nil {
		fail(w, http.StatusNotFound, "project is unavailable on this network")
		return "", "", "", false
	}
	if err = s.Chain.Eval(ctx, s.Config.Project, fmt.Sprintf("AccessJSON(%q,address(%q))", project, actor), point.Height, &role); err != nil {
		fail(w, http.StatusBadGateway, "could not check project access on Gno")
		return "", "", "", false
	}
	return point.GenesisHash, actor, role, true
}

func maintainer(role string) bool { return role == "owner" || role == "maintainer" }

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	project := readID(w, r)
	if project == "" {
		return
	}
	anchor, actor, role, ok := s.taskAccess(w, r, project)
	if !ok {
		return
	}
	page, err := offset(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	rows, err := s.store.Query(r.Context(), `SELECT id,title,description,assignee,stage,version
		FROM realm_tasks WHERE anchor=$1 AND project=$2 AND ($3 OR assignee=$4)
		ORDER BY created_at DESC,id LIMIT 100 OFFSET $5`, anchor, project, role != "", actor, page)
	if err != nil {
		s.internal(w, err)
		return
	}
	defer rows.Close()
	tasks := []task{}
	for rows.Next() {
		var item task
		if err := rows.Scan(&item.ID, &item.Title, &item.Description, &item.Assignee, &item.Stage, &item.Version); err != nil {
			s.internal(w, err)
			return
		}
		tasks = append(tasks, item)
	}
	if err := rows.Err(); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, map[string]any{"tasks": tasks, "role": role})
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	project := readID(w, r)
	if project == "" {
		return
	}
	anchor, _, role, ok := s.taskAccess(w, r, project)
	if !ok {
		return
	}
	if !maintainer(role) {
		fail(w, http.StatusForbidden, "only maintainers can create project tasks")
		return
	}
	var item task
	if !readJSON(w, r, &item) {
		return
	}
	item.Title = strings.TrimSpace(item.Title)
	if !idPattern.MatchString(item.ID) || item.Title == "" || len(item.Title) > 140 || len(item.Description) > 4000 ||
		(item.Assignee != "" && !validAddress(item.Assignee)) {
		fail(w, http.StatusBadRequest, "provide a valid task ID, title, and optional assignee wallet")
		return
	}
	tag, err := s.store.Exec(r.Context(), `INSERT INTO realm_tasks(anchor,project,id,title,description,assignee)
		VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, anchor, project, item.ID, item.Title, item.Description, item.Assignee)
	if err != nil {
		s.internal(w, err)
		return
	}
	if tag.RowsAffected() != 1 {
		fail(w, http.StatusConflict, "a task with this ID already exists")
		return
	}
	item.Stage = "todo"
	item.Version = 1
	writeJSON(w, item)
}

func canMove(role, actor, assignee, old, next string) bool {
	if old == next || (next != "todo" && next != "working" && next != "review" && next != "done") {
		return false
	}
	return maintainer(role) ||
		role == "reviewer" && old == "review" && (next == "done" || next == "working") ||
		actor == assignee && (old == "todo" && next == "working" || old == "working" && next == "review")
}

func (s *Server) moveTask(w http.ResponseWriter, r *http.Request) {
	project, id := readID(w, r), r.PathValue("task")
	if project == "" {
		return
	}
	if !idPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "invalid task ID")
		return
	}
	anchor, actor, role, ok := s.taskAccess(w, r, project)
	if !ok {
		return
	}
	var input struct {
		Stage   string
		Version int64
	}
	if !readJSON(w, r, &input) {
		return
	}
	ctx := r.Context()
	var current task
	err := s.store.QueryRow(ctx, `SELECT assignee,stage,version FROM realm_tasks
		WHERE anchor=$1 AND project=$2 AND id=$3 AND ($4 OR assignee=$5)`,
		anchor, project, id, role != "", actor).Scan(&current.Assignee, &current.Stage, &current.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "task is unavailable")
		return
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	if current.Version != input.Version {
		fail(w, http.StatusConflict, "the task was updated. Refresh the board.")
		return
	}
	if !canMove(role, actor, current.Assignee, current.Stage, input.Stage) {
		fail(w, http.StatusForbidden, "this account cannot move the task to that stage")
		return
	}
	tag, err := s.store.Exec(ctx, `UPDATE realm_tasks SET stage=$1,version=version+1
		WHERE anchor=$2 AND project=$3 AND id=$4 AND version=$5`, input.Stage, anchor, project, id, input.Version)
	if err != nil {
		s.internal(w, err)
		return
	}
	if tag.RowsAffected() != 1 {
		fail(w, http.StatusConflict, "the task was updated. Refresh the board.")
		return
	}
	writeJSON(w, map[string]string{"stage": input.Stage})
}
