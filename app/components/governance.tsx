import { useEffect, useState } from "react";
import { Gavel, Plus, Users, Vote, Wallet } from "lucide-react";
import type { Workspace } from "./console";
import { Heading, Tag } from "./dashboard";
import { Field, Value } from "./shared";
import { date, short, slug } from "../data";
import { request } from "../wallet";

type Proposal = { id: string; title: string; motion: string; status: string; yes: number; no: number; abstain: number; deadline: number; quorum: number; approval: number; voters: number };

export function Governance({ workspace }: { workspace: Workspace }) {
  const [proposals, setProposals] = useState<Proposal[]>([]);
  const [voters, setVoters] = useState<string[]>([]);
  const [selected, setSelected] = useState("");
  const [revision, setRevision] = useState(0);
  const [issue, setIssue] = useState("");
  const { address, busy, sample, run, tx, selected: project } = workspace;

  useEffect(() => {
    if (sample || !project) return;
    let current = true;
    Promise.all([request<Proposal[]>("projects/" + project.id + "/proposals"), request<string[]>("projects/" + project.id + "/voters")])
      .then(([proposals, voters]) => { if (current) { setProposals(proposals); setVoters(voters); setIssue(""); } })
      .catch(error => { if (current) setIssue(error.message); });
    return () => { current = false; };
  }, [project, revision, sample]);

  if (!project) return null;
  const projectID = project.id;
  const proposal = proposals.find(p => p.id === selected) || proposals[0];
  const sign = async (func: string, args: string[]) => {
    const result = await tx("governance", func, [projectID, ...args]);
    setRevision(value => value + 1);
    return result;
  };
  const closed = !!proposal && Date.now() / 1000 >= proposal.deadline;

  return <div>
    {issue && <p className="notice error" role="alert">{issue}</p>}
    <section className="panel view-panel">
      <Heading icon={<Gavel />} title={project.name + " governance"} />
      <p className="excerpt">A proposal records the electorate and thresholds at creation. Each eligible wallet can cast one ballot.</p>
      {proposals.length === 0 && <p className="excerpt">No proposals are listed for this project.</p>}
      {proposals.length > 0 && <Field name="Proposal"><select value={proposal?.id || ""} onChange={e => setSelected(e.target.value)}>
        {proposals.map(p => <option key={p.id} value={p.id}>{p.title}</option>)}
      </select></Field>}
      {proposal && <>
        <div className="actions"><Tag tone={proposal.status === "rejected" ? "rose" : "lilac"}>{proposal.status}</Tag></div>
        <p className="notice">{proposal.motion}</p>
        <dl><Value label="Voting closes">{date(proposal.deadline)}</Value><Value label="Quorum">{proposal.quorum / 100}% of {proposal.voters}</Value>
          <Value label="Approval">{proposal.approval / 100}%</Value><Value label="Yes / No / Abstain">{proposal.yes} / {proposal.no} / {proposal.abstain}</Value></dl>
        {proposal.status === "open" && !closed && <div className="actions">{["yes", "no", "abstain"].map(choice => <button
          key={choice} className="pill" disabled={sample || !address || busy} onClick={() => void run(() => sign("Vote", [proposal.id, choice]))}><Vote /> {choice}</button>)}</div>}
        {proposal.status === "open" && closed && <button className="pill primary" disabled={sample || !address || busy} onClick={() => void run(() => sign("Finalize", [proposal.id]))}>Finalize vote</button>}
      </>}
    </section>

    <section className="panel view-panel">
      <Heading icon={<Users />} title={"Electorate · " + voters.length} />
      {voters.length > 0 && <p className="excerpt break">{voters.map(short).join(", ")}</p>}
      <form onSubmit={e => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        void run(() => sign("SetVoter", [String(data.get("wallet")).trim(), String(data.get("action"))]));
      }}>
        <Field name="Wallet address"><input name="wallet" required placeholder="g1…" /></Field>
        <Field name="Membership"><select name="action"><option value="true">Add voter</option><option value="false">Remove voter</option></select></Field>
        <button className="pill" disabled={sample || address !== project.owner || busy}><Wallet /> Update electorate</button>
      </form>
    </section>

    <section className="panel view-panel">
      <Heading icon={<Plus />} title="Open a proposal" />
      <form onSubmit={e => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        void run(async () => {
          const id = String(data.get("id")).trim();
          if (!slug(id)) throw new Error("Enter a valid proposal ID.");
          const deadline = Math.floor(new Date(String(data.get("deadline"))).getTime() / 1000);
          const quorum = Math.round(Number(data.get("quorum")) * 100);
          const approval = Math.round(Number(data.get("approval")) * 100);
          const result = await sign("Propose", [id, String(data.get("title")).trim(), String(data.get("motion")).trim(), String(deadline), String(quorum), String(approval)]);
          setSelected(id);
          return result;
        });
      }}>
        <Field name="Proposal ID"><input name="id" required maxLength={48} placeholder="upgrade-process" /></Field>
        <Field name="Title"><input name="title" required maxLength={120} /></Field>
        <Field name="Motion" help="Use a single paragraph."><textarea name="motion" maxLength={1000} rows={3} required /></Field>
        <Field name="Voting closes"><input name="deadline" type="datetime-local" required /></Field>
        <div className="field-grid"><Field name="Quorum %"><input name="quorum" type="number" defaultValue={50} min={1} max={100} required /></Field>
          <Field name="Approval %"><input name="approval" type="number" defaultValue={67} min={51} max={100} required /></Field></div>
        <button className="pill primary" disabled={sample || !address || busy || !voters.length}><Wallet /> Open with wallet</button>
      </form>
    </section>
  </div>;
}
