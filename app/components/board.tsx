import { useEffect, useState } from "react";
import { Columns3, Plus } from "lucide-react";
import { short, slug } from "../data";
import { request } from "../wallet";
import type { Workspace } from "./console";
import { Heading, Tag } from "./dashboard";
import { Field } from "./shared";

const stages = { todo: "To do", working: "In progress", review: "In review", done: "Done" } as const;
type Stage = keyof typeof stages;
type Task = { id: string; title: string; description: string; assignee: string; stage: Stage; version: number };

export function ProjectBoard({ workspace }: { workspace: Workspace }) {
  const { address, selected, sample, busy, run } = workspace;
  const [tasks, setTasks] = useState<Task[]>([]);
  const [role, setRole] = useState("");
  const [message, setMessage] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [showNew, setShowNew] = useState(false);
  const base = selected ? "projects/" + selected.id + "/tasks" : "";

  useEffect(() => {
    if (sample || !base || !address) return;
    let current = true;
    request<{ tasks: Task[]; role: string }>(base).then(data => {
      if (current) { setTasks(data.tasks); setRole(data.role); setMessage(""); }
    }).catch(error => { if (current) setMessage(error.message); });
    return () => { current = false; };
  }, [base, sample, address, refresh]);

  const manage = role === "owner" || role === "maintainer";
  const ready = !!address && !sample && !!selected;
  function allowed(task: Task): Stage[] {
    if (manage) return Object.keys(stages).filter(stage => stage !== task.stage) as Stage[];
    if (role === "reviewer" && task.stage === "review") return ["done", "working"];
    if (task.assignee === address && task.stage === "todo") return ["working"];
    if (task.assignee === address && task.stage === "working") return ["review"];
    return [];
  }

  return <section className="panel view-panel board-panel">
    <Heading icon={<Columns3 />} title={selected ? selected.name + " board" : "Project board"}>
      {ready && <button className="pill" disabled={busy} onClick={() => setRefresh(value => value + 1)}>Refresh</button>}
      {manage && ready && <button className="pill primary" disabled={busy} onClick={() => setShowNew(value => !value)}><Plus /> Add task</button>}
    </Heading>
    {message && <p className="notice error" role="alert">{message}</p>}
    {!ready && <p className="excerpt">Connect a wallet in the live workspace to view assigned tasks or open the team board.</p>}
    {showNew && manage && ready && <form className="section-form" onSubmit={e => {
      e.preventDefault();
      const data = new FormData(e.currentTarget);
      void run(async () => {
        const id = String(data.get("id")).trim();
        if (!slug(id)) throw new Error("Use a valid task ID.");
        await request(base, { id, title: String(data.get("title")).trim(), description: String(data.get("description")), assignee: String(data.get("assignee")).trim() });
        setShowNew(false);
        setRefresh(value => value + 1);
        return "Task created.";
      });
    }}>
      <div className="field-grid"><Field name="Task ID"><input name="id" maxLength={48} required placeholder="release-approval" /></Field>
        <Field name="Title"><input name="title" maxLength={140} required /></Field></div>
      <Field name="Assignee" help="Optional Gno wallet address."><input name="assignee" placeholder="g1…" /></Field>
      <Field name="Description"><textarea name="description" rows={3} maxLength={4000} /></Field>
      <button className="pill primary" disabled={busy}>Create task</button>
    </form>}
    {ready && <div className="board-grid">
      {(Object.keys(stages) as Stage[]).map(stage => {
        const items = tasks.filter(task => task.stage === stage);
        return <section className="board-column" key={stage}><div className="panel-heading"><h2>{stages[stage]}</h2><Tag>{items.length}</Tag></div>
          {items.map(task => <article className="board-task" key={task.id}>
            <h3>{task.title}</h3>
            <p>{task.description}</p>
            {task.assignee && <small className="muted">{short(task.assignee)}</small>}
            {allowed(task).length > 0 && <form className="board-action" onSubmit={e => {
              e.preventDefault();
              const value = String(new FormData(e.currentTarget).get("stage"));
              void run(async () => {
                await request(base + "/" + task.id, { stage: value, version: task.version });
                setRefresh(revision => revision + 1);
                return "Task moved to " + stages[value as Stage].toLowerCase() + ".";
              });
            }}>
              <select name="stage" aria-label={"New stage for " + task.title}>{allowed(task).map(stage => <option key={stage} value={stage}>{stages[stage]}</option>)}</select>
              <button className="pill" disabled={busy}>Move</button>
            </form>}
          </article>)}
          {!items.length && <p className="muted empty-inline">No tasks</p>}
        </section>;
      })}
    </div>}
  </section>;
}
