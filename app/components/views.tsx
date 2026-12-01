import { useEffect, useState } from "react";
import {
  Activity, ArrowDownToLine, ArrowRight, ArrowUpRight, BookOpen, Boxes, Code2, Coins, FolderGit2, GitBranch,
  Globe, Plus, ScanLine, Settings2, ShieldCheck, UserCog, Users, Wallet,
} from "lucide-react";
import type { Bounty, Page, Project, Receipt, Scan } from "../data";
import { date, gnot, packagePath, packages, sampleActivity, short, slug } from "../data";
import { request } from "../wallet";
import type { Workspace } from "./console";
import { Heading, Tag } from "./dashboard";
import { CardButton, download, Field, SampleNotice, Value, ViewHeader } from "./shared";
import { Governance } from "./governance";
import { ProjectBoard } from "./board";
import { ChainActivity } from "./chain-activity";
import { ProjectVault } from "./treasury";
import { ProjectIntegrations } from "./integrations";

export function ProjectView({ workspace, items, action, select, nextPage }: {
  workspace: Workspace; items: Project[]; action: string; select: (id: string) => void; nextPage?: () => Promise<string>;
}) {
  const [filter, setFilter] = useState("");
  const { selected, address, sample, busy, go, run, tx } = workspace;
  return <>
    <ViewHeader title="Projects" subtitle="Manage workspace ownership and project roles.">
      <button className="pill" onClick={() => go("projects", "organizations")}><Users /> Organizations</button>
      <button className="pill primary" onClick={() => go("projects", action === "new" ? "" : "new")}><Plus /> New project</button>
    </ViewHeader>
    <SampleNotice workspace={workspace} />
    <div className="view-grid">
      <section className="panel view-panel">
        <Heading icon={<FolderGit2 />} title="Project directory" />
        <input type="search" value={filter} onChange={e => setFilter(e.target.value)} placeholder="Find a project…" aria-label="Find a project" />
        {items.filter(p => (p.name + " " + p.id).toLowerCase().includes(filter.toLowerCase())).map(item =>
          <CardButton key={item.id} label={item.name} detail={item.description || item.id} selected={selected?.id === item.id} onClick={() => select(item.id)}><ArrowRight /></CardButton>)}
        {!items.length && <p className="empty-inline muted">Register your first workspace with a connected wallet.</p>}
        {nextPage && items.length >= 20 && <button className="pill" disabled={busy} onClick={() => void run(nextPage)}>Load more</button>}
      </section>
      <div>
        {action === "new" && <section className="panel view-panel">
          <Heading icon={<Plus />} title="Register project" />
          <form onSubmit={e => {
            e.preventDefault();
            const data = new FormData(e.currentTarget);
            const id = String(data.get("id")).trim();
            const name = String(data.get("name")).trim();
            void run(async () => {
              if (!slug(id)) throw new Error("Use a lowercase ID with letters, digits, and internal hyphens.");
              const result = await tx("project", "Register", [id, name]);
              select(id);
              return result;
            });
          }}>
            <Field name="Project name"><input name="name" required maxLength={80} placeholder="Agora Protocol" /></Field>
            <Field name="Project ID" help="Once registered, this ID is public and unique on the network."><input name="id" required maxLength={48} placeholder="agora-protocol" /></Field>
            <button className="pill primary" disabled={sample || !address || busy}><Wallet /> Register with wallet</button>
          </form>
        </section>}
        {selected && <section className="panel view-panel">
          <Heading icon={<Globe />} title={selected.name} />
          {selected.description && <p className="excerpt">{selected.description}</p>}
          <dl><Value label="Project ID">{selected.id}</Value><Value label="Owner">{short(selected.owner)}</Value>
            <Value label="Registration">{sample ? "Example project" : date(selected.created)}</Value></dl>
          <div className="actions">
            <button className="pill" onClick={() => go("guard")}><ShieldCheck /> Verification</button>
            <button className="pill" onClick={() => go("projects", action === "governance" ? "" : "governance")}>Governance</button>
            <button className="pill" onClick={() => go("projects", action === "board" ? "" : "board")}>Project board</button>
            {!sample && <button className="pill" onClick={() => go("projects", action === "integrations" ? "" : "integrations")}><GitBranch /> Integrations</button>}
            {workspace.config && !sample && <a className="pill" href={workspace.config.web + "/" + workspace.config.project.split("/").slice(1).join("/") + ":" + selected.id} target="_blank" rel="noreferrer">gnoweb <ArrowUpRight /></a>}
          </div>
        </section>}
        {selected && action === "governance" && <Governance key={selected.id} workspace={workspace} />}
        {selected && action !== "governance" && (action === "team" || selected.owner === address) && <section className="panel view-panel">
          <Heading icon={<UserCog />} title="Project permissions" />
          <p className="excerpt">Maintainers can publish receipts and fund bounties. Reviewers can approve eligible submissions. The project owner grants or revokes access.</p>
          <form onSubmit={e => {
            e.preventDefault();
            const data = new FormData(e.currentTarget);
            const account = String(data.get("account")).trim();
            const role = String(data.get("role"));
            const expiry = String(data.get("expiry"));
            const seconds = expiry ? Math.floor(new Date(expiry).getTime() / 1000) : 0;
            void run(() => role === "revoke" ? tx("project", "Revoke", [selected.id, account]) : tx("project", "Grant", [selected.id, account, role, String(seconds)]));
          }}>
            <Field name="Wallet address"><input name="account" required placeholder="g1…" /></Field>
            <Field name="Role"><select name="role"><option value="reviewer">Reviewer</option><option value="maintainer">Maintainer</option><option value="revoke">Revoke access</option></select></Field>
            <Field name="Expiry" help="Optional. Use your local time."><input type="datetime-local" name="expiry" /></Field>
            <button className="pill primary" disabled={sample || selected.owner !== address || busy}>Update onchain</button>
          </form>
        </section>}
      </div>
    </div>
    {selected && action === "board" && <ProjectBoard key={selected.id + address} workspace={workspace} />}
    {selected && action === "integrations" && <ProjectIntegrations key={selected.id + address} workspace={workspace} project={selected} />}
  </>;
}

type KitSource = { path: string; source: string; sourceHash?: string; height?: number };

export function KitView({ workspace }: { workspace: Workspace }) {
  const [filter, setFilter] = useState("");
  const [category, setCategory] = useState("");
  const [selected, setSelected] = useState(packages[0]);
  const [artifact, setArtifact] = useState<KitSource>();
  const [sourceError, setSourceError] = useState("");
  const [role, setRole] = useState("Reviewer");
  const [expiry, setExpiry] = useState("");
  const live = !workspace.sample;
  const namespace = live ? workspace.config?.namespace ?? "realm" : "realm";
  const path = packagePath(selected, namespace);
  const file = selected.id;
  const categories = [...new Set(packages.map(module => module.category))];
  const visible = packages.filter(module => (!category || module.category === category) &&
    (module.name + " " + module.description + " " + packagePath(module, namespace)).toLowerCase().includes(filter.toLowerCase()));
  const expiration = expiry ? Math.floor(new Date(expiry).getTime() / 1000) : 0;
  const policy = 'import "' + packagePath(packages[0], namespace) + '"\n\naccess.Grant{Role: access.' + role + ', Expires: ' + expiration + '}';
  useEffect(() => {
    let current = true;
    setArtifact(undefined);
    setSourceError("");
    const load = live ? request<KitSource>("kit/" + file) : fetch("/kit-source/" + file).then(async response => {
      if (!response.ok) throw new Error("Source unavailable");
      return { path, source: await response.text() };
    });
    load.then(result => { if (current) setArtifact(result); }).catch(error => {
      if (current) setSourceError(error instanceof Error ? error.message : "Source unavailable");
    });
    return () => { current = false; };
  }, [file, live, path]);
  const source = artifact?.path === path ? artifact.source : "";

  return <>
    <ViewHeader title="Realm Kit" subtitle="Find reusable Gno packages, inspect source, and configure an access policy." />
    <div className="view-grid">
      <section className="panel view-panel">
        <Heading icon={<Boxes />} title="Package library" />
        <div className="field-grid">
          <Field name="Search packages"><input type="search" value={filter} onChange={e => setFilter(e.target.value)} placeholder="Search by name or path" /></Field>
          <Field name="Category"><select value={category} onChange={e => setCategory(e.target.value)}><option value="">All categories</option>{categories.map(item => <option key={item}>{item}</option>)}</select></Field>
        </div>
        {visible.map(item => (
          <CardButton key={item.id} label={item.name} detail={packagePath(item, namespace)} onClick={() => setSelected(item)} selected={selected.id === item.id}><Tag tone="blue">{item.category}</Tag></CardButton>
        ))}
        {!visible.length && <p className="excerpt">No packages match this filter.</p>}
      </section>
      <section className="panel view-panel">
        <Heading icon={<Code2 />} title={selected.name} />
        <p className="excerpt">{selected.description}</p>
        <dl>
          <Value label="Package path"><code>{path}</code></Value>
          <Value label="License">MIT</Value>
          <Value label="Dependencies">{selected.dependencies.join(", ") || "Gno standard library"}</Value>
          {artifact && "sourceHash" in artifact && <Value label={"SHA-256 at block " + artifact.height}><code>{artifact.sourceHash}</code></Value>}
        </dl>
        <h3>Import and use</h3>
        <pre className="code"><code>{'import "' + path + '"\n\n' + selected.usage}</code></pre>
        <details>
          <summary>Package source</summary>
          <pre className="code"><code>{source || sourceError || "Reading source…"}</code></pre>
        </details>
        <div className="actions">
          <button className="pill" disabled={!source} onClick={() => download(file + ".gno", source)}><ArrowDownToLine /> Source</button>
          {live && workspace.config?.web && source && <a className="pill" href={workspace.config.web + "/" + path.split("/").slice(1).join("/")} target="_blank" rel="noreferrer">View on gnoweb <ArrowUpRight /></a>}
        </div>
      </section>
    </div>
    <section className="panel view-panel">
      <Heading icon={<UserCog />} title="Permissions builder" />
      <div className="field-grid">
        <Field name="Role"><select value={role} onChange={e => setRole(e.target.value)}><option>Reviewer</option><option>Maintainer</option></select></Field>
        <Field name="Expiry" help="Leave blank for a grant without expiry."><input type="datetime-local" value={expiry} onChange={e => setExpiry(e.target.value)} /></Field>
      </div>
      <pre className="code"><code>{policy}</code></pre>
      <button className="pill" onClick={() => download("realm-access-snippet.txt", policy)}><ArrowDownToLine /> Download snippet</button>
    </section>
  </>;
}

type Monitor = { target: string; baseline: string; status: string; changed: string[]; lastChecked: string };
type SavedScan = { hash: string; target: string; createdAt: string; public: boolean };

export function GuardView({ workspace, receipts }: { workspace: Workspace; receipts: Receipt[] }) {
  const [mode, setMode] = useState("chain");
  const [report, setReport] = useState<Scan>();
  const [monitors, setMonitors] = useState<Monitor[]>([]);
  const [advice, setAdvice] = useState<{ advice: string; model: string; report: string }>();
  const [savedScans, setSavedScans] = useState<SavedScan[]>([]);
  const [savedOffset, setSavedOffset] = useState(0);
  const [savedRevision, setSavedRevision] = useState(0);
  const [savedIssue, setSavedIssue] = useState("");
  const { sample, address, selected, run, tx, busy } = workspace;
  const canSavePrivately = !sample && workspace.config?.privateReports;

  useEffect(() => {
    if (!canSavePrivately || !address) {
      setSavedScans([]);
      return;
    }
    let current = true;
    request<SavedScan[]>("guard/reports?offset=" + savedOffset).then(reports => {
      if (current) { setSavedScans(reports); setSavedIssue(""); }
    }).catch(error => { if (current) setSavedIssue(error.message); });
    return () => { current = false; };
  }, [address, canSavePrivately, savedOffset, savedRevision]);

  const loadMonitors = async () => {
    if (selected && !sample) setMonitors(await request<Monitor[]>("projects/" + selected.id + "/monitors"));
  };

  useEffect(() => {
    if (sample || !selected) return;
    let current = true;
    const path = "projects/" + selected.id + "/monitors";
    const load = () => { request<Monitor[]>(path).then(rows => { if (current) setMonitors(rows); }).catch(() => {}); };
    load();
    const timer = window.setInterval(load, 20_000);
    return () => { current = false; window.clearInterval(timer); };
  }, [sample, selected]);

  const currentReceipt = report && receipts.find(r => r.report === report.hash && !r.revoked);
  const privateReport = report?.visibility === "private";
  async function scan(form: HTMLFormElement) {
    const data = new FormData(form);
    const input: Record<string, unknown> = { target: String(data.get("target")).trim(), compare: mode === "chain" || data.get("compare") === "on" };
    if (canSavePrivately) input.visibility = data.get("visibility");
    if (mode === "github") {
      input.repository = String(data.get("repository")).trim();
      input.directory = String(data.get("directory")).trim();
      input.revision = String(data.get("revision")).trim();
    }
    if (mode === "paste") {
      input.revision = String(data.get("revision")).trim();
      input.files = { [String(data.get("filename")).trim()]: String(data.get("source")) };
    }
    setReport(await request<Scan>("guard/scan", input));
    setSavedOffset(0);
    setSavedRevision(value => value + 1);
    return "Guard report generated.";
  }
  return <>
    <ViewHeader title="Realm Guard" subtitle="Review Gno sources, compare deployments, and publish verification receipts." />
    <SampleNotice workspace={workspace} />
    <div className="view-grid">
      <section className="panel view-panel">
        <Heading icon={<ScanLine />} title="Run a scan" />
        <form onSubmit={e => { e.preventDefault(); const form = e.currentTarget; void run(() => scan(form)); }}>
          <Field name="Source"><select value={mode} onChange={e => setMode(e.target.value)}>
            <option value="chain">Deployed Gno package</option><option value="github">Public GitHub commit</option><option value="paste">Paste a Gno file</option>
          </select></Field>
          <Field name="Gno package path"><input name="target" required placeholder="gno.land/r/realm/project/v1" maxLength={128} /></Field>
          {mode === "github" && <>
            <Field name="GitHub repository"><input name="repository" required placeholder="owner/repository" /></Field>
            <Field name="Package directory"><input name="directory" placeholder="contracts/r/project" /></Field>
            <Field name="Commit SHA"><input name="revision" required minLength={40} maxLength={40} placeholder="40-character commit SHA" /></Field>
          </>}
          {mode === "paste" && <>
            <div className="field-grid"><Field name="Filename"><input name="filename" required defaultValue="contract.gno" /></Field>
              <Field name="Source revision"><input name="revision" maxLength={120} placeholder="Optional commit or tag" /></Field></div>
            <Field name="Gno source"><textarea name="source" required className="source-input" placeholder="package contract" /></Field>
          </>}
          {mode !== "chain" && <label className="check"><input type="checkbox" name="compare" /> Compare with deployed source</label>}
          {canSavePrivately ? <Field name="Report visibility" help="Public reports can be downloaded by anyone with the digest.">
            <select name="visibility" defaultValue="private"><option value="private">Private to your wallet</option><option value="public">Public</option></select>
          </Field> : <p className="excerpt">This workspace stores reports as public artifacts. Use the local Realm CLI for private scans.</p>}
          <button className="pill primary" disabled={sample || !address || busy}><ScanLine /> Scan source</button>
        </form>
      </section>

      <div>
        {canSavePrivately && address && <section className="panel view-panel">
          <Heading icon={<BookOpen />} title="Saved Guard reports" />
          {savedIssue && <p className="notice error" role="status">{savedIssue}</p>}
          {!savedScans.length && !savedIssue && <p className="excerpt">Scans saved privately with this wallet appear here.</p>}
          {savedScans.map(item => <CardButton key={item.hash} label={item.target} detail={new Date(item.createdAt).toLocaleString()}
            selected={report?.hash === item.hash} onClick={() => void run(async () => {
              setReport(await request<Scan>("guard/reports/" + item.hash));
            })}>
            <Tag tone={item.public ? "blue" : "neutral"}>{item.public ? "Published" : "Private"}</Tag><ArrowRight />
          </CardButton>)}
          <div className="actions">
            {savedOffset > 0 && <button className="pill" onClick={() => setSavedOffset(savedOffset - 20)}>Newer reports</button>}
            {savedScans.length === 20 && <button className="pill" onClick={() => setSavedOffset(savedOffset + 20)}>Older reports</button>}
          </div>
        </section>}
        <section className="panel view-panel">
          <Heading icon={<ShieldCheck />} title="Verification history" />
          {receipts.length === 0 && <p className="excerpt">{sample ? "Open a live workspace to see wallet-signed receipts." : "No receipts published for this project."}</p>}
          {receipts.map(receipt => <div className="record-row" key={receipt.report}>
            <span><strong>{receipt.target.split("/").at(-2) || receipt.target}</strong><small>{short(receipt.report)} · {date(receipt.created)}</small></span>
            <a className="pill" href={"/receipts/" + receipt.project + "/" + receipt.report}>{receipt.revoked ? "Revoked" : "Receipt"} <ArrowUpRight /></a>
          </div>)}
        </section>
        <section className="panel view-panel">
          <Heading icon={<Activity />} title="Deployment monitoring" />
          {!monitors.length && <p className="excerpt">Set a matching, published report as the baseline for recurring source and dependency checks.</p>}
          {monitors.map(item => <div className="record-row" key={item.target}><span><strong>{item.target}</strong><small>{item.changed?.join(", ") || (item.status === "pending" ? "Awaiting first check" : new Date(item.lastChecked).toLocaleString())}</small></span>
            <Tag tone={item.status === "changed" || item.status === "revoked" ? "rose" : "blue"}>{item.status}</Tag>
          </div>)}
        </section>
      </div>
    </div>
    {report && <section className="panel view-panel report-panel">
      <Heading icon={<BookOpen />} title="Guard report">
        <a className="pill" href={privateReport ? "/api/guard/reports/" + report.hash + "/artifact" : "/api/artifacts/report/" + report.hash} download={report.hash + ".json"}><ArrowDownToLine /> JSON</a>
      </Heading>
      <dl>
        <Value label="Target">{report.report.target}</Value>
        <Value label="Visibility">{privateReport ? "Private to your wallet" : "Public"}</Value>
        <Value label="Rule set">{report.report.version}</Value>
        <Value label="Source SHA-256"><code>{report.report.sourceHash}</code></Value>
        {report.report.deployment && <Value label="Deployment">{report.report.deployment.matches ? "Source matches" : "Source differs"} · block {report.report.deployment.height}</Value>}
        <Value label="Gno tests">{report.report.test?.status || "Not run"}</Value>
      </dl>
      {report.report.findings.length ? report.report.findings.map((item, index) => <article className="finding" key={index}>
        <Tag tone={item.severity === "high" ? "rose" : item.severity === "medium" ? "gold" : "lilac"}>{item.severity} · {item.rule}</Tag>
        <h3>{item.message}</h3><p className="muted">{item.file ? item.file + ":" + item.line : "Package scope"}</p><p>{item.remediation}</p>
      </article>) : <p className="excerpt">No findings from the enabled rules.</p>}
      {report.report.deployment && Object.keys(report.report.deployment.dependencies).length > 0 && <details><summary>Dependency fingerprints</summary>
        <pre className="code">{JSON.stringify(report.report.deployment.dependencies, null, 2)}</pre>
      </details>}
      <div className="actions">
        {privateReport ? <button className="pill" disabled={!address || busy} onClick={() => {
          if (!window.confirm("Make these report bytes public? Anyone with the digest will be able to download them.")) return;
          void run(async () => {
            setReport(await request<Scan>("guard/reports/" + report.hash + "/publish", { confirm: true }));
            setSavedRevision(value => value + 1);
            return "Report published.";
          });
        }}><Globe /> Make report public</button> :
        <button className="pill primary" disabled={sample || !selected || !address || busy || !!currentReceipt} onClick={() => selected && void run(() => tx("verify", "Publish", [selected.id, report.hash, report.report.sourceHash, report.report.target]))}>
          <Wallet /> {currentReceipt ? "Receipt published" : "Publish receipt"}
        </button>}
        {currentReceipt && report.report.deployment?.matches && selected && <button className="pill" disabled={busy} onClick={() => void run(async () => {
          await request("projects/" + selected.id + "/monitors", { hash: report.hash }); await loadMonitors(); return "Monitoring baseline saved.";
        })}>Monitor deployment</button>}
        {currentReceipt && selected && <button className="pill" disabled={busy || !address} onClick={() => void run(() => tx("verify", "Revoke", [selected.id, report.hash]))}>Revoke receipt</button>}
      </div>
      {workspace.config?.assistant && address && !privateReport && <form className="section-form" onSubmit={e => {
        e.preventDefault();
        const intent = String(new FormData(e.currentTarget).get("intent"));
        void run(async () => {
          setAdvice(await request("guard/assistant", { hash: report.hash, intent }));
          return "Model suggestions ready.";
        });
      }}>
        <Field name="Report assistance" help="The configured model receives the finding locations and remediation notes.">
          <select name="intent"><option value="summary">Summarize findings</option><option value="remediation">Plan remediations</option><option value="tests">Suggest defensive tests</option></select>
        </Field>
        <button className="pill" disabled={busy}>Ask configured model</button>
        {advice?.report === report.hash && <div className="notice model-advice"><strong>{advice.model} suggestions</strong><p>{advice.advice}</p></div>}
      </form>}
    </section>}
  </>;
}

export function TreasuryView({ bounties, workspace }: { bounties: Bounty[]; workspace: Workspace }) {
  const { sample, go, selected } = workspace;
  const sums = bounties.reduce((totals, b) => [totals[0] + b.amount, totals[1] + b.locked, totals[2] + b.paid, totals[3] + b.refunded], [0, 0, 0, 0]);
  return <>
    <ViewHeader title="Treasury" subtitle={sample ? "Example bounty balances and payouts." : "Project vaults, payment approvals, and bounty settlements."}>
      <button className="pill" onClick={() => download("realm-escrow.csv", [
        "project,bounty,reward_ugnot,locked_ugnot,paid_ugnot,refunded_ugnot",
        ...bounties.map(b => [b.project, b.id, b.amount, b.locked, b.paid, b.refunded].join(",")),
      ].join("\n"), "text/csv")}><ArrowDownToLine /> Export CSV</button>
    </ViewHeader>
    <SampleNotice workspace={workspace} />
    {!sample && (selected ? <ProjectVault key={selected.id} workspace={workspace} project={selected} /> :
      <section className="panel view-panel"><Heading icon={<Coins />} title="Project vault" />
        <p className="excerpt">Register a project to set up its treasury.</p>
        <button className="pill" onClick={() => go("projects", "new")}>Register a project</button>
      </section>)}
    <div className="treasury-metrics">
      {["Committed", "Locked", "Paid", "Refunded"].map((name, i) => <section key={name} className={"panel treasury-total " + ["gold", "blue", "lilac", "peach"][i]}><span>{name}</span><strong>{gnot(sums[i])} <small>GNOT</small></strong></section>)}
    </div>
    <section className="panel view-panel">
      <Heading icon={<Coins />} title="Bounty ledger" />
      {bounties.length === 0 && <p className="excerpt">Fund a bounty to start tracking escrow.</p>}
      {bounties.map(b => <CardButton key={b.id} label={b.title} detail={b.project + " · " + gnot(b.paid) + " GNOT paid"} onClick={() => go("bounties", "id-" + b.id)}>
        <Tag tone={b.locked ? "blue" : "neutral"}>{gnot(b.locked)} GNOT locked</Tag>
      </CardButton>)}
    </section>
  </>;
}

export function SettingsView({ workspace, activity, receipts, items, check, preview, connectWallet, signOut }: {
  workspace: Workspace; activity: boolean; receipts: Receipt[]; items: Bounty[];
  check: () => Promise<boolean>; preview: () => void; connectWallet: () => void; signOut: () => Promise<boolean>;
}) {
  const { sample, config, address, busy, go } = workspace;
  return <>
    <ViewHeader title={activity ? "Activity" : "Settings"} subtitle={activity ? "Verification and bounty activity from your workspace." : "Manage your wallet and choose a workspace."} />
    <div className="view-grid">
      <section className="panel view-panel">
        {activity ? <><Heading icon={<Activity />} title="Recent records" />
          {sample ? sampleActivity.map(item => <CardButton key={item.title} label={item.title} detail={item.detail} onClick={() => go(item.page)}><Tag tone={item.tone}>{item.label}</Tag></CardButton>) : <>
            {receipts.map(r => <CardButton key={r.report} label={r.revoked ? "Receipt revoked" : "Receipt published"} detail={r.target + " · " + date(r.created)} onClick={() => go("guard")}><Tag tone="lilac">Guard</Tag></CardButton>)}
            {items.map(b => <CardButton key={b.id} label={b.title} detail={gnot(b.locked) + " GNOT in escrow"} onClick={() => go("bounties", "id-" + b.id)}><Tag tone="blue">Bounties</Tag></CardButton>)}
            {items.length === 0 && receipts.length === 0 && <p className="excerpt">No verification receipts or funded bounties yet.</p>}
          </>}
        </> : <>
          <Heading icon={<Settings2 />} title="Workspace connection" />
          <dl><Value label="Workspace">{sample ? "Example workspace" : config?.network}</Value><Value label="Chain ID">{sample ? "Example" : config?.chainId}</Value>
            <Value label="Wallet">{sample || !address ? "Disconnected" : address}</Value></dl>
          <div className="actions">
            {sample ? <button className="pill primary" disabled={busy} onClick={() => void check()}><Globe /> Open live workspace</button> : <button className="pill" onClick={preview}>Browse example data</button>}
            {!sample && !address && <button className="pill primary" disabled={busy} onClick={connectWallet}><Wallet /> Connect Adena</button>}
            {!sample && address && <button className="pill" disabled={busy} onClick={() => void signOut()}>Sign out</button>}
          </div>
        </>}
      </section>
      <section className="panel view-panel">
        <Heading icon={<GitBranch />} title="Developer resources" />
        <a className="record-row" href="https://docs.gno.land" target="_blank" rel="noreferrer"><span><strong>Gno documentation</strong><small>Build, test, and deploy packages</small></span><ArrowUpRight /></a>
        <a className="record-row" href="https://docs.adena.app" target="_blank" rel="noreferrer"><span><strong>Adena Wallet</strong><small>Set up a Gno wallet and network</small></span><ArrowUpRight /></a>
        <a className="record-row" href="/api/health"><span><strong>Network status</strong><small>Current block and chain identity</small></span><ArrowUpRight /></a>
      </section>
    </div>
    {activity && !sample && <ChainActivity go={go} />}
  </>;
}
