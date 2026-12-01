import { useEffect, useState } from "react";
import { ArrowLeft, ArrowRight, Building2, Clipboard, Link, Plus, Users } from "lucide-react";
import type { Workspace } from "./console";
import { Heading, Tag } from "./dashboard";
import { CardButton, Field, SampleNotice, Value, ViewHeader } from "./shared";
import { request } from "../wallet";

type Role = "owner" | "admin" | "member";
type Organization = { id: string; name: string; owner: string; role: Role };
type Details = Organization & {
  members: { wallet: string; role: Role }[];
  projects: string[];
  audit: { id: number; actor: string; action: string; subject: string; createdAt: string }[];
};

export function Organizations({ workspace }: { workspace: Workspace }) {
  const { address, busy, sample, run, go } = workspace;
  const [orgs, setOrgs] = useState<Organization[]>([]);
  const [selection, select] = useState("");
  const [detail, setDetail] = useState<Details>();
  const [revision, refresh] = useState(0);
  const [page, setPage] = useState(0);
  const [issue, setIssue] = useState("");
  const [invite, setInvite] = useState<{ org: string; token: string }>();
  const id = selection || orgs[0]?.id || "";
  const current = detail?.id === id ? detail : undefined;
  const enabled = !!address && !sample;

  useEffect(() => {
    if (!enabled) return;
    let active = true;
    request<Organization[]>("organizations?offset=" + page).then(items => {
      if (active) { setOrgs(items); setIssue(""); }
    }).catch(error => { if (active) setIssue(error.message); });
    return () => { active = false; };
  }, [enabled, page, revision]);

  useEffect(() => {
    if (!id || !enabled) return;
    let active = true;
    request<Details>("organizations/" + id).then(item => {
      if (active) { setDetail(item); setIssue(""); }
    }).catch(error => { if (active) { setDetail(undefined); setIssue(error.message); } });
    return () => { active = false; };
  }, [enabled, id, revision]);

  const root = "organizations/" + id;
  const manage = current?.role === "owner" || current?.role === "admin";
  const update = (endpoint: string, payload: object, message: string) => void run(async () => {
    await request(endpoint, payload);
    refresh(value => value + 1);
    return message;
  });

  return <>
    <ViewHeader title="Organizations" subtitle="Manage members and verified Gno project links.">
      <button className="pill" onClick={() => go("projects")}><ArrowLeft /> Projects</button>
    </ViewHeader>
    <SampleNotice workspace={workspace} />
    {!enabled && !sample && <p className="notice">Connect your wallet to open organizations.</p>}
    {issue && <p className="notice error" role="status">{issue}</p>}
    {enabled && <div className="view-grid">
      <div>
        <section className="panel view-panel">
          <Heading icon={<Building2 />} title="Your organizations" />
          {!orgs.length && <p className="excerpt">Create an organization or accept an invitation.</p>}
          {orgs.map(org => <CardButton key={org.id} label={org.name} detail={org.id} selected={id === org.id}
            onClick={() => { select(org.id); setInvite(undefined); }}><Tag>{org.role}</Tag><ArrowRight /></CardButton>)}
          <div className="actions">
            {page > 0 && <button className="pill" onClick={() => setPage(page - 20)}>Previous</button>}
            {orgs.length === 20 && <button className="pill" onClick={() => setPage(page + 20)}>Next</button>}
          </div>
        </section>
        <section className="panel view-panel">
          <Heading icon={<Plus />} title="Create organization" />
          <form onSubmit={event => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            void run(async () => {
              const item = await request<{ id: string }>("organizations", { id: data.get("id"), name: data.get("name") });
              select(item.id);
              refresh(value => value + 1);
              return "Organization created.";
            });
          }}>
            <Field name="Name"><input name="name" required maxLength={80} /></Field>
            <Field name="Organization ID"><input name="id" required maxLength={48} pattern="[a-z0-9]+(?:-[a-z0-9]+)*" /></Field>
            <button className="pill primary" disabled={busy}>Create</button>
          </form>
        </section>
        <section className="panel view-panel">
          <Heading icon={<Link />} title="Accept invitation" />
          <form onSubmit={event => {
            event.preventDefault();
            const token = String(new FormData(event.currentTarget).get("token")).trim();
            void run(async () => {
              const item = await request<{ id: string }>("organizations/accept", { token });
              select(item.id);
              refresh(value => value + 1);
              return "Organization joined.";
            });
          }}>
            <Field name="Invitation code"><input name="token" required maxLength={64} autoComplete="off" /></Field>
            <button className="pill" disabled={busy}>Accept</button>
          </form>
        </section>
      </div>
      {current && <div>
        <section className="panel view-panel">
          <Heading icon={<Users />} title={current.name}><Tag tone="blue">{current.role}</Tag></Heading>
          <dl><Value label="Owner wallet"><code>{current.owner}</code></Value></dl>
          {current.members.map(member => <div className="record-row" key={member.wallet}>
            <span><strong>{member.wallet}</strong><small>{member.role}</small></span>
            {manage && (current.role === "owner" || member.role === "member") && <form className="actions" onSubmit={event => {
              event.preventDefault();
              const role = new FormData(event.currentTarget).get("role");
              if (role === "owner" && !window.confirm("Transfer this organization to the selected member?")) return;
              update(root + "/members/" + member.wallet, { role }, "Membership updated.");
            }}>
              <select name="role" aria-label={"Action for " + member.wallet}>
                {current.role === "owner" && <><option value={member.role === "admin" ? "member" : "admin"}>{member.role === "admin" ? "Set member" : "Set admin"}</option><option value="owner">Transfer ownership</option></>}
                <option value="remove">Remove</option>
              </select>
              <button className="pill" disabled={busy}>Apply</button>
            </form>}
          </div>)}
          {manage && <form className="section-form" onSubmit={event => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            void run(async () => {
              const result = await request<{ token: string }>(root + "/invites", { wallet: String(data.get("wallet")).trim(), role: data.get("role") });
              setInvite({ org: id, token: result.token });
              refresh(value => value + 1);
              return "Invitation created.";
            });
          }}>
            <Field name="Invite wallet"><input name="wallet" required placeholder="g1…" /></Field>
            <Field name="Organization role"><select name="role"><option value="member">Member</option>
              {current.role === "owner" && <option value="admin">Admin</option>}
            </select></Field>
            <button className="pill primary" disabled={busy}>Create invitation</button>
          </form>}
          {invite?.org === id && <div className="notice">
            <p>Share this code with the invited wallet. It expires in seven days.</p>
            <code className="break">{invite.token}</code>
            <div className="actions"><button className="pill" onClick={() => void run(async () => {
              await navigator.clipboard.writeText(invite.token);
              return "Invitation copied.";
            })}><Clipboard /> Copy code</button></div>
          </div>}
        </section>
        <section className="panel view-panel">
          <Heading icon={<Link />} title="Linked projects" />
          {current.projects.map(project => <div className="record-row" key={project}><span><strong>{project}</strong></span>
            {manage && <button className="pill" disabled={busy} onClick={() => update(root + "/projects/" + project, { attached: false }, "Project unlinked.")}>Unlink</button>}
          </div>)}
          {manage && <form onSubmit={event => {
            event.preventDefault();
            const project = String(new FormData(event.currentTarget).get("project")).trim();
            update(root + "/projects/" + encodeURIComponent(project), { attached: true }, "Project linked.");
          }}>
            <Field name="Project ID" help="Linking requires the project's onchain owner wallet."><input name="project" maxLength={48} required /></Field>
            <button className="pill" disabled={busy}>Link project</button>
          </form>}
        </section>
        {manage && <section className="panel view-panel">
          <Heading icon={<Clipboard />} title="Organization activity" />
          {current.audit.map(entry => <div className="record-row" key={entry.id}><span><strong>{entry.action}</strong>
            <small>{entry.subject || entry.actor} · {new Date(entry.createdAt).toLocaleString()}</small></span></div>)}
        </section>}
      </div>}
    </div>}
  </>;
}
