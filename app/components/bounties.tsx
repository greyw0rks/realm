import { useEffect, useState } from "react";
import { ArrowRight, ArrowUpRight, BriefcaseBusiness, Coins, FileCheck, Plus, Wallet } from "lucide-react";
import type { Bounty, Submission, Terms } from "../data";
import { date, gnot, micro, short, slug } from "../data";
import { request } from "../wallet";
import type { Workspace } from "./console";
import { Heading, Tag } from "./dashboard";
import { CardButton, external, Field, SampleNotice, Value, ViewHeader } from "./shared";
import { bountyBriefs, bountyRepository, type BountyBrief } from "../bounty-briefs";

export function BountyView({ workspace, items, action }: { workspace: Workspace; items: Bounty[]; action: string }) {
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("all");
  const [offset, setOffset] = useState<number | null>(null);
  const [older, setOlder] = useState<Bounty[]>([]);
  const { go, sample, busy, run } = workspace;
  const all = [...items, ...older.filter(item => !items.some(b => b.id === item.id))];
  const brief = action.startsWith("brief-") ? bountyBriefs.find(item => item.id === action.slice(6)) : undefined;
  const id = action.startsWith("id-") ? action.slice(3) : brief?.id || "";
  const bounty = all.find(item => item.id === id);
  const visible = all.filter(b => (filter === "all" || (filter === "funded" ? b.locked > 0 : b.locked === 0)) &&
    (b.title + " " + b.project).toLowerCase().includes(query.toLowerCase()));

  return <>
    <ViewHeader title="Realm Bounties" subtitle="Find funded Gno work and follow payouts from submission to settlement.">
      <a className="pill" href="/bounties">Contribution briefs <ArrowUpRight /></a>
      <button className="pill primary" onClick={() => go("bounties", action === "new" ? "" : "new")}><Plus /> Fund a bounty</button>
    </ViewHeader>
    <SampleNotice workspace={workspace} />
    <div className="view-grid">
      <section className="panel view-panel">
        <Heading icon={<BriefcaseBusiness />} title="Bounty directory" />
        <div className="field-grid"><Field name="Search"><input type="search" value={query} onChange={e => setQuery(e.target.value)} placeholder="Title or project" /></Field>
          <Field name="Status"><select value={filter} onChange={e => setFilter(e.target.value)}><option value="all">All bounties</option><option value="funded">Funded</option><option value="settled">Settled</option></select></Field></div>
        {visible.length === 0 && <p className="excerpt">No bounties match this view.</p>}
        {visible.map(item => <CardButton key={item.id} label={item.title} detail={item.project + " · Closes " + date(item.deadline)} selected={item.id === id} onClick={() => go("bounties", "id-" + item.id)}>
          <Tag tone={item.locked ? "orchid" : "neutral"}>{gnot(item.amount)} GNOT</Tag><ArrowRight />
        </CardButton>)}
        {!sample && items.length >= 20 && offset !== -1 && <button className="pill" disabled={busy} onClick={() => void run(async () => {
          const nextOffset = offset ?? items.length;
          const page = await request<Bounty[]>("bounties?offset=" + nextOffset);
          setOlder(prev => [...prev, ...page]);
          setOffset(page.length < 20 ? -1 : nextOffset + page.length);
        })}>Load more</button>}
      </section>
      {bounty ? <BountyDetail key={bounty.id} bounty={bounty} workspace={workspace} /> :
        action === "new" || brief ? <Fund key={brief?.id || "new"} workspace={workspace} brief={brief} /> :
        <section className="panel view-panel"><Heading icon={<Coins />} title="Escrow and milestones" /><p className="excerpt">Choose a bounty to see its funded reward, deadline, and milestone status.</p></section>}
    </div>
  </>;
}

function Fund({ workspace, brief }: { workspace: Workspace; brief?: BountyBrief }) {
  const { sample, address, busy, selected, run, tx, go } = workspace;
  return <section className="panel view-panel">
    <Heading icon={<Coins />} title="Fund a bounty" />
    <form onSubmit={e => {
      e.preventDefault();
      const data = new FormData(e.currentTarget);
      void run(async () => {
        if (!selected) throw new Error("Register and select a project first.");
        const id = String(data.get("id")).trim();
        if (!slug(id)) throw new Error("Use lowercase letters, digits, and internal hyphens for the bounty ID.");
        const amount = micro(String(data.get("amount")));
        const count = Number(data.get("count"));
        const deadline = Math.floor(new Date(String(data.get("deadline"))).getTime() / 1000);
        if (amount < BigInt(count) || amount > 1_000_000_000_000n || deadline <= Date.now() / 1000 || deadline > Date.now() / 1000 + 180 * 86400) {
          throw new Error("Choose a funded amount per milestone and a deadline within 180 days.");
        }
        const { hash } = await request<{ hash: string }>("artifacts/terms", {
          description: String(data.get("description")).trim(), acceptance: String(data.get("acceptance")).trim(),
          repository: String(data.get("repository")).trim(),
        });
        const result = await tx("bounties", "Fund", [selected.id, id, String(data.get("title")).trim(), hash,
          String(deadline), String(count), String(data.get("arbiter")).trim()], String(amount) + "ugnot");
        go("bounties", "id-" + id);
        return result;
      });
    }}>
      <p className="excerpt">Project {selected?.name || "unselected"}. The wallet funds the full reward when you publish.</p>
      <Field name="Title"><input name="title" required maxLength={100} placeholder="Add treasury integration tests" defaultValue={brief?.title} /></Field>
      <Field name="Bounty ID"><input name="id" required maxLength={48} placeholder="treasury-tests" defaultValue={brief?.id} /></Field>
      <Field name="Description"><textarea name="description" required maxLength={5000} rows={3} defaultValue={brief?.description} /></Field>
      <Field name="Acceptance criteria"><textarea name="acceptance" required maxLength={3000} rows={3} defaultValue={brief?.acceptance.map(rule => "- " + rule).join("\n")} /></Field>
      <Field name="Repository or issue URL"><input type="url" name="repository" maxLength={500} placeholder="https://github.com/…" defaultValue={brief ? bountyRepository : undefined} /></Field>
      <div className="field-grid">
        <Field name="Reward (GNOT)"><input name="amount" required placeholder="25" inputMode="decimal" /></Field>
        <Field name="Milestones" help="The reward splits evenly."><input name="count" type="number" min="1" max="8" defaultValue="1" required /></Field>
      </div>
      <Field name="Submission deadline"><input name="deadline" type="datetime-local" required /></Field>
      <Field name="Arbitrator wallet" help="Optional. Enables disputes until the review window closes."><input name="arbiter" placeholder="g1…" /></Field>
      <p className="excerpt">Review ends seven days after the deadline. Unresolved disputes become refundable after 14 days.</p>
      <button className="pill primary" disabled={sample || !address || !selected || busy}><Wallet /> Fund with wallet</button>
    </form>
  </section>;
}

function BountyDetail({ bounty, workspace }: { bounty: Bounty; workspace: Workspace }) {
  const [terms, setTerms] = useState<Terms>();
  const [submissions, setSubmissions] = useState<Submission[]>([]);
  const [milestone, setMilestone] = useState(1);
  const [role, setRole] = useState("");
  const [evidence, setEvidence] = useState<{ reference: string; notes: string }>();
  const [issue, setIssue] = useState("");
  const { sample, address, busy, run, tx } = workspace;
  const phase = bounty.milestones[milestone - 1];

  useEffect(() => {
    if (!bounty.terms) return;
    let alive = true;
    request<Terms>("artifacts/terms/" + bounty.terms).then(item => { if (alive) setTerms(item); })
      .catch(() => { if (alive) setIssue("Terms artifact is unavailable on this Realm instance."); });
    return () => { alive = false; };
  }, [bounty.terms]);
  useEffect(() => {
    if (sample) return;
    let alive = true;
    request<Submission[]>("bounties/" + bounty.id + "/submissions?milestone=" + milestone).then(items => {
      if (alive) setSubmissions(items);
    }).catch(() => { if (alive) setIssue("Submissions could not be loaded."); });
    if (address) request<{ role: string }>("projects/" + bounty.project + "/access?address=" + encodeURIComponent(address))
      .then(item => { if (alive) setRole(item.role); }).catch(() => {});
    return () => { alive = false; };
  }, [bounty, milestone, address, sample]);
  const reviewing = address && address !== bounty.arbiter && (address === bounty.funder || !!role);
  const contributor = address && !reviewing && address !== bounty.arbiter;
  const waiting = sample || !address || busy;
  const repository = terms && external(terms.repository);
  const reference = evidence && external(evidence.reference);

  return <section className="panel view-panel">
    <Heading icon={<BriefcaseBusiness />} title={bounty.title} />
    {issue && <p className="notice" role="status">{issue}</p>}
    {terms && <><p className="excerpt">{terms.description}</p><p className="excerpt"><strong>Acceptance criteria</strong><br />{terms.acceptance}</p>
      {repository && <a className="pill" href={repository} target="_blank" rel="noreferrer">Repository <ArrowUpRight /></a>}</>}
    <dl><Value label="Project">{bounty.project}</Value><Value label="Reward">{gnot(bounty.amount)} GNOT</Value>
      <Value label="Locked">{gnot(bounty.locked)} GNOT</Value><Value label="Paid">{gnot(bounty.paid)} GNOT</Value>
      <Value label="Submission deadline">{date(bounty.deadline)}</Value><Value label="Arbitrator">{bounty.arbiter ? short(bounty.arbiter) : "None"}</Value></dl>
    <Field name="Milestone">
      <select value={milestone} onChange={e => { setMilestone(Number(e.target.value)); setEvidence(undefined); setSubmissions([]); }}>
        {bounty.milestones.map((status, i) => <option key={i} value={i + 1}>{i + 1} · {status}</option>)}
      </select>
    </Field>
    <Heading icon={<FileCheck />} title="Submissions" />
    {!submissions.length && <p className="excerpt">No submissions for this milestone.</p>}
    {submissions.map(item => <div key={item.contributor} className="record-row">
      <span><strong>{short(item.contributor)}</strong><small>{short(item.evidence)}</small></span>
      <button className="pill" disabled={busy} onClick={() => void run(async () => {
        setEvidence(await request("artifacts/evidence/" + item.evidence));
      })}>Evidence</button>
      {reviewing && phase === "open" && <button className="pill primary" disabled={waiting || Date.now() / 1000 >= bounty.deadline + 7 * 86400} onClick={() => {
        void run(() => tx("bounties", "Approve", [bounty.id, String(milestone), item.contributor]));
      }}>Pay</button>}
    </div>)}
    {evidence && <div className="notice"><p>{reference ? <a href={reference} rel="noreferrer" target="_blank">{reference}</a> : evidence.reference}</p><p>{evidence.notes}</p></div>}
    {contributor && phase === "open" && Date.now() / 1000 < bounty.deadline && <form className="section-form" onSubmit={e => {
      e.preventDefault();
      const data = new FormData(e.currentTarget);
      void run(async () => {
        const { hash } = await request<{ hash: string }>("artifacts/evidence", { reference: String(data.get("reference")).trim(), notes: String(data.get("notes")).trim() });
        return tx("bounties", "Submit", [bounty.id, String(milestone), hash]);
      });
    }}>
      <Field name="Work reference" help="Link a pull request, commit, or deliverable."><input name="reference" required maxLength={500} placeholder="https://github.com/…" /></Field>
      <Field name="Notes and testing instructions"><textarea name="notes" rows={3} maxLength={2500} /></Field>
      <button className="pill primary" disabled={waiting}><Wallet /> Submit work</button>
    </form>}
    {address === bounty.funder && (phase === "open" && Date.now() / 1000 >= bounty.deadline + 7 * 86400 || phase === "disputed") &&
      <button className="pill section-form" disabled={waiting} onClick={() => void run(() => tx("bounties", "Refund", [bounty.id, String(milestone)]))}>Request eligible refund</button>}
    {bounty.arbiter && phase === "open" && Date.now() / 1000 < bounty.deadline + 7 * 86400 && submissions.some(item => address === bounty.funder || address === item.contributor) && <form className="section-form" onSubmit={e => {
      e.preventDefault();
      const data = new FormData(e.currentTarget);
      void run(async () => {
        const { hash } = await request<{ hash: string }>("artifacts/evidence", { reference: "Dispute statement", notes: String(data.get("notes")).trim() });
        return tx("bounties", "OpenDispute", [bounty.id, String(milestone), String(data.get("contributor")), hash]);
      });
    }}>
      <Field name="Disputed submission"><select name="contributor">{submissions.filter(item => address === bounty.funder || item.contributor === address).map(item => <option value={item.contributor} key={item.contributor}>{short(item.contributor)}</option>)}</select></Field>
      <Field name="Dispute statement"><textarea name="notes" required rows={3} maxLength={2500} /></Field>
      <button className="pill" disabled={waiting}>Open dispute</button>
    </form>}
    {address && address === bounty.arbiter && phase === "disputed" && <form className="section-form" onSubmit={e => {
      e.preventDefault();
      const data = new FormData(e.currentTarget);
      void run(async () => {
        const payout = micro(String(data.get("payout")));
        const { hash } = await request<{ hash: string }>("artifacts/evidence", { reference: "Dispute decision", notes: String(data.get("notes")).trim() });
        return tx("bounties", "Resolve", [bounty.id, String(milestone), String(payout), hash]);
      });
    }}>
      <Field name="Payout (GNOT)" help="Enter 0 to refund the entire milestone."><input name="payout" required inputMode="decimal" /></Field>
      <Field name="Decision"><textarea name="notes" required rows={3} maxLength={2500} /></Field>
      <button className="pill primary" disabled={waiting}>Resolve dispute</button>
    </form>}
  </section>;
}
