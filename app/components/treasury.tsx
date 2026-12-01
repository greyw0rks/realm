import { useEffect, useState } from "react";
import { ClipboardCheck, Coins, ExternalLink, RefreshCw, Wallet } from "lucide-react";
import { gnot, micro, short, slug, type Project } from "../data";
import { request } from "../wallet";
import type { Workspace } from "./console";
import type { TreasuryOverview } from "../../sdk/typescript";
import { Heading, Tag } from "./dashboard";
import { Field, Value } from "./shared";

const maxPayment = 1_000_000_000_000n;
const day = 86_400;
const pageSize = 20;

function amount(data: FormData, key: string, maximum: bigint) {
  const value = micro(String(data.get(key)).trim());
  if (value <= 0n || value > maximum) throw new Error("Enter an amount up to " + gnot(maximum) + " GNOT.");
  return value;
}

function dateTime(seconds: number) {
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(seconds * 1000);
}

export function ProjectVault({ workspace, project }: { workspace: Workspace; project: Project }) {
  const { address, busy, config, run, tx } = workspace;
  const [overview, setOverview] = useState<TreasuryOverview>();
  const [role, setRole] = useState("");
  const [offset, setOffset] = useState(0);
  const [issue, setIssue] = useState("");
  const [revision, setRevision] = useState(0);
  const path = "projects/" + project.id + "/";
  const enabled = Boolean(config?.treasury);

  useEffect(() => {
    if (!enabled) return;
    let active = true;
    request<TreasuryOverview>(path + "treasury?offset=" + offset).then(value => {
      if (active) { setOverview(value); setIssue(""); }
    }).catch(error => { if (active) setIssue(error.message); });
    return () => { active = false; };
  }, [enabled, offset, path, revision]);

  useEffect(() => {
    if (!address) return;
    let active = true;
    request<{ role: string }>(path + "access?address=" + encodeURIComponent(address)).then(value => {
      if (active) setRole(value.role);
    }).catch(() => { if (active) setRole(""); });
    return () => { active = false; };
  }, [address, path, revision]);

  const vault = overview?.vault;
  const disabled = !address || busy;
  const sign = async (method: string, args: string[], send?: string) => {
    const result = await tx("treasury", method, [project.id, ...args], send);
    setRevision(value => value + 1);
    return result;
  };

  return <section className="panel view-panel">
    <Heading icon={<Coins />} title={project.name + " vault"}>
      {enabled && <button className="pill" type="button" onClick={() => setRevision(value => value + 1)}><RefreshCw /> Refresh</button>}
    </Heading>
    {!enabled && <p className="excerpt">The configured Realm API does not advertise a Treasury realm.</p>}
    {issue && <p className="notice error" role="status">{issue}</p>}
    {enabled && !overview && !issue && <p className="excerpt">Loading treasury policy and payment requests…</p>}
    {overview && !vault && <form onSubmit={event => {
      event.preventDefault();
      const data = new FormData(event.currentTarget);
      void run(async () => {
        const reviewers = String(data.get("reviewers")).trim().split(/[\s,]+/);
        const required = Number(data.get("threshold"));
        if (new Set(reviewers).size !== reviewers.length || reviewers.length < required || reviewers.length > 32) {
          throw new Error("Enter up to 32 distinct reviewer wallets and a threshold they can meet.");
        }
        const limit = amount(data, "limit", maxPayment);
        const period = Number(data.get("period")) * day;
        const delay = Number(data.get("delay")) * 3600;
        return sign("Configure", [reviewers.join(","), String(required), String(limit), String(period), String(delay)]);
      });
    }}>
      <p className="excerpt">The project owner sets the reviewer wallets, spending limit, and execution delay once. Choose reviewers who can keep their wallet access.</p>
      <Field name="Reviewer wallet addresses" help="Separate Gno addresses with spaces or new lines."><textarea name="reviewers" required maxLength={1400} rows={3} placeholder="g1…" /></Field>
      <div className="field-grid">
        <Field name="Approvals required"><input name="threshold" type="number" min={1} max={32} defaultValue={2} required /></Field>
        <Field name="Spending cap per period (GNOT)"><input name="limit" inputMode="decimal" required /></Field>
        <Field name="Spending period (days)"><input name="period" type="number" min={1} max={365} defaultValue={30} required /></Field>
        <Field name="Delay after approval (hours)"><input name="delay" type="number" min={0} max={168} defaultValue={24} required /></Field>
      </div>
      <button className="pill primary" disabled={disabled || address !== project.owner}><Wallet /> Configure vault</button>
    </form>}
    {overview && vault && <>
      <dl className="field-grid">
        <Value label="Available">{gnot(BigInt(vault.available))} GNOT</Value>
        <Value label="Remaining this period">{gnot(vault.remaining)} of {gnot(vault.limit)} GNOT</Value>
        <Value label="Spending period">{vault.period / day} days</Value>
        <Value label="Execution delay">{vault.delay / 3600} hours</Value>
        <Value label="Approvals required">{vault.required} of {vault.reviewers.length}</Value>
        <Value label="Reviewers"><span className="break">{vault.reviewers.join(", ")}</span></Value>
      </dl>
      <div className="field-grid vault-forms">
        <form onSubmit={event => {
          event.preventDefault();
          const data = new FormData(event.currentTarget);
          void run(() => sign("Deposit", [], String(amount(data, "amount", (1n << 63n) - 1n - BigInt(vault.available))) + "ugnot"));
        }}>
          <Field name="Deposit (GNOT)"><input name="amount" required placeholder="25" inputMode="decimal" /></Field>
          <button className="pill" disabled={disabled}><Wallet /> Deposit with wallet</button>
        </form>
        <form onSubmit={event => {
          event.preventDefault();
          const data = new FormData(event.currentTarget);
          void run(async () => {
            const id = String(data.get("id")).trim();
            if (!slug(id)) throw new Error("Use lowercase letters, digits, and internal hyphens for the payment ID.");
            const quantity = amount(data, "amount", BigInt(vault.limit));
            if (quantity > BigInt(vault.available)) throw new Error("The payment exceeds the available balance.");
            const deadline = Math.floor(new Date(String(data.get("deadline"))).getTime() / 1000);
            const now = Date.now() / 1000;
            if (!Number.isFinite(deadline) || deadline <= now + vault.delay || deadline > now + 30 * day) {
              throw new Error("Choose a deadline after the execution delay and within 30 days.");
            }
            const { hash } = await request<{ hash: string }>("artifacts/evidence", {
              reference: "Treasury payment " + id, notes: String(data.get("memo")).trim(),
            });
            const result = await sign("RequestPayment", [id, String(data.get("recipient")).trim(), String(quantity), hash, String(deadline)]);
            setOffset(0);
            return result;
          });
        }}>
          <div className="field-grid">
            <Field name="Payment ID"><input name="id" maxLength={48} required /></Field>
            <Field name="Payment (GNOT)"><input name="amount" inputMode="decimal" required /></Field>
          </div>
          <Field name="Recipient wallet"><input name="recipient" placeholder="g1…" required /></Field>
          <Field name="Payment deadline"><input name="deadline" type="datetime-local" required /></Field>
          <Field name="Public payment note"><textarea name="memo" rows={2} maxLength={1000} required /></Field>
          <button className="pill primary" disabled={disabled || (role !== "owner" && role !== "maintainer")}><Wallet /> Request payment</button>
        </form>
      </div>
      <Heading icon={<ClipboardCheck />} title="Payment requests" />
      {!overview.payments.length && <p className="excerpt">No payment requests on this page.</p>}
      {overview.payments.map(payment => {
        const now = Date.now() / 1000;
        const canApprove = payment.status === "pending" && now + vault.delay < payment.deadline &&
          vault.reviewers.includes(address) && !payment.approvals.includes(address);
        const canExecute = payment.status === "approved" && now >= payment.opens && now < payment.deadline &&
          payment.amount <= vault.remaining && BigInt(payment.amount) <= BigInt(vault.available);
        return <article className="bounty-detail" key={payment.id}>
          <div className="record-row"><span><strong>{payment.id} · {gnot(payment.amount)} GNOT</strong>
            <small title={payment.recipient}>To {short(payment.recipient)} · {payment.approvals.length}/{vault.required} approvals · Closes {dateTime(payment.deadline)}</small></span>
            <Tag tone={payment.status === "paid" ? "lilac" : "neutral"}>{payment.status}</Tag>
          </div>
          {payment.status === "approved" && <p className="excerpt">Execution opens {dateTime(payment.opens)}.</p>}
          <div className="actions">
            <a className="pill" href={"/api/artifacts/evidence/" + payment.digest} target="_blank" rel="noreferrer"><ExternalLink /> Payment note</a>
            {canApprove && <button className="pill" disabled={disabled} onClick={() => void run(() => sign("ApprovePayment", [payment.id]))}>Approve</button>}
            {canExecute && <button className="pill primary" disabled={disabled} onClick={() => void run(() => sign("ExecutePayment", [payment.id]))}>Execute payment</button>}
            {payment.status === "pending" && payment.creator === address &&
              <button className="pill" disabled={disabled} onClick={() => void run(() => sign("CancelPayment", [payment.id]))}>Cancel request</button>}
          </div>
        </article>;
      })}
      <div className="actions">
        {offset > 0 && <button className="pill" onClick={() => setOffset(offset - pageSize)}>Newer requests</button>}
        {overview.payments.length === pageSize && <button className="pill" onClick={() => setOffset(offset + pageSize)}>Older requests</button>}
      </div>
    </>}
  </section>;
}
