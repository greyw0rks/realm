import { useEffect, useState } from "react";
import { ArrowUpRight, Clipboard, GitPullRequest, Webhook } from "lucide-react";
import { request } from "../wallet";
import { short, type Project } from "../data";
import type { Workspace } from "./console";
import { Heading, Tag } from "./dashboard";
import { Field } from "./shared";

type Hook = { id: string; url: string; revoked: boolean; deliveries: {
  id: string; kind: string; status: string; attempts: number; httpStatus: number | null
}[] };
type GitHub = {
  connection: { repository: string; directory: string; target: string; active: boolean } | null;
  jobs: { id: string; sha: string; status: string; detail: string }[];
};

export function ProjectIntegrations({ workspace, project }: { workspace: Workspace; project: Project }) {
  const [hooks, setHooks] = useState<Hook[]>();
  const [github, setGitHub] = useState<GitHub>();
  const [proof, setProof] = useState<{ proof: string; path: string }>();
  const [secret, setSecret] = useState("");
  const [issue, setIssue] = useState("");
  const [revision, refresh] = useState(0);
  const root = "projects/" + project.id;
  const hookEnabled = workspace.config?.webhooks;
  const app = workspace.config?.githubApp;
  const { address, busy, run } = workspace;
  const owner = address === project.owner;

  useEffect(() => {
    if (!address) return;
    let active = true;
    Promise.all([
      hookEnabled ? request<Hook[]>(root + "/webhooks") : Promise.resolve(undefined),
      app ? request<GitHub>(root + "/github") : Promise.resolve(undefined),
    ]).then(([targets, settings]) => {
      if (active) { setHooks(targets); setGitHub(settings); setIssue(""); }
    }).catch(error => { if (active) setIssue(error.message); });
    return () => { active = false; };
  }, [address, app, hookEnabled, revision, root]);

  const update = (path: string, payload: object, message: string) => void run(async () => {
    await request(root + path, payload);
    refresh(value => value + 1);
    return message;
  });

  return <>
    {!address && <p className="notice">Connect a project maintainer wallet to manage integrations.</p>}
    {issue && <p className="notice error" role="status">{issue}</p>}
    <div className="view-grid">
      <section className="panel view-panel">
        <Heading icon={<Webhook />} title="Signed webhooks">
          {hooks && <button className="pill" onClick={() => refresh(value => value + 1)}>Refresh</button>}
        </Heading>
        {!hookEnabled && <p className="excerpt">Webhook delivery is unavailable on this instance.</p>}
        {hooks && <>
          <form onSubmit={event => {
            event.preventDefault();
            const url = String(new FormData(event.currentTarget).get("url")).trim();
            void run(async () => {
              const result = await request<{ signingKey: string }>(root + "/webhooks", { url });
              setSecret(result.signingKey);
              refresh(value => value + 1);
              return "Webhook created.";
            });
          }}>
            <Field name="Callback URL" help="Realm sends signed events from this project to a public HTTPS endpoint.">
              <input type="url" name="url" placeholder="https://example.com/events" required maxLength={500} />
            </Field>
            <button className="pill primary" disabled={busy}>Add webhook</button>
          </form>
          {secret && <div className="notice">
            <p>Copy the signing key now. It is shown once.</p><code className="break">{secret}</code>
            <div className="actions"><button className="pill" onClick={() => void run(async () => {
              await navigator.clipboard.writeText(secret);
              return "Signing key copied.";
            })}><Clipboard /> Copy key</button></div>
          </div>}
          {hooks.map(hook => <article className="bounty-detail" key={hook.id}>
            <div className="record-row"><span><strong>{hook.url}</strong></span>
              {hook.revoked ? <Tag>Revoked</Tag> : <button className="pill" disabled={busy}
                onClick={() => update("/webhooks/" + hook.id + "/revoke", {}, "Webhook revoked.")}>Revoke</button>}
            </div>
            {hook.deliveries.map(item => <div className="record-row" key={item.id}><span><strong>{item.kind}</strong>
              <small>Delivery {item.id} · {item.attempts} attempts{item.httpStatus && " · HTTP " + item.httpStatus}</small></span>
              <Tag tone={item.status === "failed" ? "rose" : "neutral"}>{item.status}</Tag>
            </div>)}
          </article>)}
        </>}
      </section>
      <section className="panel view-panel">
        <Heading icon={<GitPullRequest />} title="GitHub pull request checks" />
        {!app && <p className="excerpt">This instance does not have a GitHub App configured.</p>}
        {github && <>
          {owner && !github.connection?.active && <form onSubmit={event => {
            event.preventDefault();
            const data = new FormData(event.currentTarget);
            void run(async () => {
              const result = await request<{ proof: string; path: string }>(root + "/github/start", {
                repository: String(data.get("repository")).trim(), directory: String(data.get("directory")).trim(),
                target: String(data.get("target")).trim(),
              });
              setProof(result);
              refresh(value => value + 1);
              return "Repository proof created.";
            });
          }}>
            <Field name="Repository"><input name="repository" placeholder="owner/repository" defaultValue={github.connection?.repository} required /></Field>
            <Field name="Package directory"><input name="directory" defaultValue={github.connection?.directory} placeholder="contracts/myrealm" /></Field>
            <Field name="Gno package path"><input name="target" defaultValue={github.connection?.target} required placeholder="gno.land/r/team/myrealm/v1" /></Field>
            <button className="pill" disabled={busy}>Create repository proof</button>
          </form>}
          {proof && <div className="notice">
            <p>Commit this code as <code>{proof.path}</code> on the default branch.</p><code className="break">{proof.proof}</code>
          </div>}
          {owner && github.connection && !github.connection.active && <form className="section-form" onSubmit={event => {
            event.preventDefault();
            update("/github/activate", { installation: String(new FormData(event.currentTarget).get("installation")).trim() }, "GitHub repository connected.");
            setProof(undefined);
          }}>
            <a className="pill" href={"https://github.com/apps/" + app + "/installations/new"} target="_blank" rel="noreferrer">Install GitHub App <ArrowUpRight /></a>
            <Field name="Installation ID"><input name="installation" inputMode="numeric" pattern="[0-9]+" required /></Field>
            <button className="pill primary" disabled={busy}>Connect repository</button>
          </form>}
          {github.connection?.active && <div className="record-row"><span><strong>{github.connection.repository}</strong><small>{github.connection.target}</small></span>
            {owner && <button className="pill" disabled={busy} onClick={() => update("/github/disconnect", {}, "GitHub repository disconnected.")}>Disconnect</button>}
          </div>}
          {github.jobs.map(job => <div className="record-row" key={job.id}><span><strong>{short(job.sha)}</strong><small>{job.detail || "Awaiting check"}</small></span>
            <Tag tone={job.status === "failed" ? "rose" : "neutral"}>{job.status}</Tag></div>)}
        </>}
      </section>
    </div>
  </>;
}
