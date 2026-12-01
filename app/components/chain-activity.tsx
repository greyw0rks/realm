import { useEffect, useState } from "react";
import { Activity, ArrowDownToLine, ArrowRight } from "lucide-react";
import type { Workspace } from "./console";
import type { Page } from "../data";
import { Heading, Tag } from "./dashboard";
import { download } from "./shared";
import { request } from "../wallet";

type ChainEvent = { height: number; tx: number; index: number; kind: string; attributes: Record<string, string> };
type Feed = { events: ChainEvent[]; fromHeight: number; indexedHeight: number; head: number; counts: Record<string, number> };

const labels: Record<string, string> = {
  ProjectRegistered: "Project registered", ProjectRoleGranted: "Project role granted", ProjectRoleRevoked: "Project role revoked",
  VerificationPublished: "Verification receipt published", VerificationRevoked: "Verification receipt revoked",
  BountyFunded: "Bounty funded", BountySubmitted: "Work submitted", BountySettled: "Milestone settled",
  BountyDisputed: "Dispute opened", BountyDisputeResolved: "Dispute resolved",
  GovernanceProposalOpened: "Proposal opened", GovernanceElectorateUpdated: "Electorate updated",
  GovernanceVoteRecorded: "Ballot recorded", GovernanceProposalFinalized: "Proposal finalized",
  VaultConfigured: "Vault configured", VaultDeposited: "Vault funded", VaultPaymentRequested: "Payment requested",
  VaultPaymentApproved: "Payment approved", VaultPaymentExecuted: "Payment sent", VaultPaymentCancelled: "Payment cancelled",
};

export function ChainActivity({ go }: { go: Workspace["go"] }) {
  const [feed, setFeed] = useState<Feed>();
  const [issue, setIssue] = useState("");
  useEffect(() => {
    let active = true;
    function refresh() {
      request<Feed>("activity").then(result => {
        if (active) { setFeed(result); setIssue(""); }
      }).catch(err => { if (active) setIssue(err.message); });
    }
    refresh();
    const timer = window.setInterval(refresh, 15_000);
    return () => { active = false; window.clearInterval(timer); };
  }, []);

  return <section className="panel view-panel">
    <Heading icon={<Activity />} title="Onchain activity">
      {feed && <button className="pill" onClick={() => download("realm-activity.json", JSON.stringify(feed, null, 2), "application/json")}><ArrowDownToLine /> JSON</button>}
    </Heading>
    {issue && <p className="notice error" role="status">{issue}</p>}
    {!feed && !issue && <p className="excerpt">Loading indexed events…</p>}
    {feed && <>
      <p className="excerpt">Blocks {feed.fromHeight}–{feed.indexedHeight} indexed · chain head {feed.head}</p>
      <div className="facts activity-counts">
        {[["Projects registered", "ProjectRegistered"], ["Receipts published", "VerificationPublished"], ["Milestones settled", "BountySettled"]].map(([label, kind]) =>
          <span key={kind}><small>{label}</small><strong>{feed.counts[kind] || 0}</strong></span>)}
      </div>
      {!feed.events.length && <p className="excerpt">No Realm events have been indexed yet.</p>}
      {feed.events.map(event => {
        const id = event.attributes.bounty || event.attributes.project || "";
        const page: Page = event.attributes.bounty ? "bounties" : event.kind.startsWith("Verification") ? "guard" :
          event.kind.startsWith("Vault") ? "treasury" : "projects";
        return <button type="button" className="record-row" key={[event.height, event.tx, event.index].join("-")} onClick={() => {
          go(page, event.attributes.bounty ? "id-" + event.attributes.bounty : "");
        }}>
          <span><strong>{labels[event.kind] || event.kind}</strong><small>Block {event.height}{id && " · " + id}</small></span>
          <Tag tone={page === "bounties" ? "blue" : "lilac"}>{page[0].toUpperCase() + page.slice(1)}</Tag><ArrowRight />
        </button>;
      })}
    </>}
  </section>;
}
