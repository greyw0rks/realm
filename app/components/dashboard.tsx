import {
  Activity, ArrowDownLeft, ArrowRight, ArrowUpRight, Bell, Boxes, Braces, BriefcaseBusiness,
  CalendarDays, CircleCheck, CircleHelp, Coins, ExternalLink, FolderGit2, GitBranch,
  Globe, Layers3, Plus, ScanLine, ShieldCheck, Target, TriangleAlert, Users, Wallet,
} from "lucide-react";
import type { ReactNode } from "react";
import type { Activity as Event, Bounty, Config, Page, Project, Receipt } from "../data";
import { date, gnot, packages, sampleActivity, short } from "../data";

export function IconButton({ children, label, onClick }: { children: ReactNode; label: string; onClick: () => void }) {
  return <button type="button" className="icon-button" aria-label={label} title={label} onClick={onClick}>{children}</button>;
}

export function Heading({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return <div className="panel-heading"><div className="heading-label"><span className="ink-icon">{icon}</span><h2>{title}</h2></div><div className="heading-actions">{children}</div></div>;
}

export function Tag({ children, tone = "neutral" }: { children: ReactNode; tone?: string }) {
  return <span className={"tag " + tone}><i />{children}</span>;
}

const sampleDeployments: Record<string, string> = {
  agora: "gno.land/r/agora/core/v1", commons: "gno.land/p/commons/roles/v1",
  loom: "gno.land/r/loom/registry/v1", atlas: "gno.land/r/atlas/escrow/v1",
};

type Props = {
  sample: boolean; projects: Project[]; bounties: Bounty[]; receipts: Receipt[]; selected: Project | undefined;
  config: Config | undefined; go: (page: Page, action?: string) => void; select: (id: string) => void;
};

export function Dashboard({ sample, projects, bounties, receipts, selected, config, go, select }: Props) {
  const open = bounties.filter(item => item.locked > 0);
  const total = bounties.reduce((sum, item) => sum + item.locked, 0);
  const verified = receipts.filter(r => !r.revoked);
  const selectedBounties = bounties.filter(bounty => bounty.project === selected?.id);
  const paid = selectedBounties.reduce((sum, bounty) => sum + bounty.paid, 0);
  const pledged = selectedBounties.reduce((sum, bounty) => sum + bounty.amount, 0);
  const fundingPercent = pledged ? Math.round(paid / pledged * 100) : 0;
  const events: Event[] = sample ? sampleActivity : [
    ...receipts.map(r => ({
      title: r.revoked ? "Verification receipt revoked" : "Verification receipt published",
      detail: date(r.created) + " · " + short(r.report), label: "Guard", page: "guard" as const, tone: "lilac",
    })),
    ...selectedBounties.map(b => ({
      title: b.title, detail: gnot(b.amount) + " GNOT · " + (b.locked ? "In escrow" : "Settled"),
      label: "Bounties", page: "bounties" as const, tone: "blue",
    })),
  ].slice(0, 3);
  const metrics = [
    { label: "Active projects", value: String(projects.length).padStart(2, "0"), detail: "Registered workspaces", icon: <FolderGit2 />, tone: "gold", page: "projects" },
    { label: "Kit packages", value: String(packages.length).padStart(2, "0"), detail: "Reusable Gno libraries", icon: <Boxes />, tone: "blue", page: "kit" },
    { label: "Verification receipts", value: sample ? "08" : String(verified.length).padStart(2, "0"), detail: sample ? "3 across this workspace" : "Active for this project", icon: <ShieldCheck />, tone: "lilac", page: "guard" },
    { label: "Open findings", value: sample ? "03" : "—", detail: sample ? "1 medium · 2 low" : "Open the latest report", icon: <TriangleAlert />, tone: "peach", page: "guard" },
    { label: "Funded bounties", value: String(open.length).padStart(2, "0"), detail: "Accepting or reviewing work", icon: <BriefcaseBusiness />, tone: "orchid", page: "bounties" },
    { label: "Locked in escrow", value: gnot(total), detail: "GNOT reserved for contributors", icon: <Coins />, tone: "rose", page: "treasury" },
  ];
  return <>
    <div className="workspace-strip">
      <div className="workspace-title"><h1>Workspace overview</h1><span>{sample ? "Example workspace" : config?.network || "Live workspace"}</span></div>
      <div className="workspace-projects" aria-label="Switch active project">
        {projects.slice(0, 3).map((project, index) => (
          <button key={project.id} className="project-switch" aria-pressed={selected?.id === project.id} onClick={() => select(project.id)}>
            <span className={"project-mini ident-" + index}>{index === 0 ? <Layers3 /> : index === 1 ? <Braces /> : <GitBranch />}</span>
            <span><strong>{project.name}</strong><small>{index === 0 && sample ? "Governance realm" : index === 1 && sample ? "Package library" : index === 2 && sample ? "Developer tooling" : short(project.owner)}</small></span>
            {sample && <Tag tone={index === 0 ? "rose" : index === 1 ? "orchid" : "lilac"}>{index === 0 ? "Active" : index === 1 ? "Library" : "Testnet"}</Tag>}
          </button>
        ))}
      </div>
    </div>

    <div className="dashboard-grid">
      <div className="dashboard-main">
        <section className="panel summary-panel">
          <Heading icon={<Activity />} title="Workspace summary">
            <IconButton label="Open projects" onClick={() => go("projects")}><ExternalLink /></IconButton>
            <IconButton label="New project" onClick={() => go("projects", "new")}><Plus /></IconButton>
          </Heading>
          <div className="metric-grid">
            {metrics.map(metric => <button className={"metric " + metric.tone} key={metric.label} onClick={() => go(metric.page as Page)}>
              <span className="metric-title"><span className="metric-icon">{metric.icon}</span><span>{metric.label}</span><span className="metric-arrow"><ArrowUpRight /></span></span>
              <strong>{metric.value}</strong>
              <span className="metric-detail">{metric.detail}</span>
            </button>)}
          </div>
        </section>
        <div className="dashboard-lower">
          <section className="panel readiness-panel">
            <Heading icon={<Target />} title="Release readiness">
              <IconButton label="Open Guard verification" onClick={() => go("guard")}><ArrowUpRight /></IconButton>
            </Heading>
            <Progress name="Verification" icon={<ShieldCheck />} value={sample ? 80 : selected && receipts.length ? Math.round(verified.length / receipts.length * 100) : 0} tone="lilac"
              facts={sample ? [["Checks passed", "8 / 10"], ["Open findings", "3"], ["Latest release", "v1.4.0"]] : [["Active", String(verified.length)], ["Receipts", String(receipts.length)], ["Scope", selected ? "Project" : "—"]]} />
            <Progress name="Bounty delivery" icon={<Wallet />} value={sample ? 60 : fundingPercent} tone="rose"
              facts={sample ? [["Milestones", "3 / 5"], ["In review", "1"], ["Paid out", "900 GNOT"]] : [["Bounties", String(selectedBounties.length)], ["Paid out", gnot(paid) + " GNOT"], ["Committed", gnot(pledged) + " GNOT"]]} />
          </section>
          <section className="panel activity-panel">
            <Heading icon={<Layers3 />} title="Recent activity">
              <IconButton label="Open activity" onClick={() => go("settings", "activity")}><ArrowUpRight /></IconButton>
            </Heading>
            <div className="activity-intro">
              <p>{sample ? "Release progress" : "Bounty payout progress"}</p>
              <div role="progressbar" aria-label="Release progress" aria-valuenow={sample ? 55 : fundingPercent} className="track outlined">
                <span style={{ width: (sample ? 55 : fundingPercent) + "%" }} />
              </div>
              <div className="progress-scale"><span>0%</span><span>25%</span><span>50%</span><span>75%</span><span>100%</span></div>
            </div>
            <div className="activity-list">
              {events.length === 0 && <p className="muted empty-inline">Publish a receipt or fund a bounty to start the activity feed.</p>}
              {events.map((event, index) => <button className="activity-row" key={index} onClick={() => go(event.page)}>
                <span><strong>{event.title}</strong><small>{event.detail}</small></span><Tag tone={event.tone}>{event.label}</Tag>
              </button>)}
            </div>
          </section>
        </div>
      </div>

      <aside className="dashboard-side">
        <section className="panel focus-panel" aria-label="Active project">
          <div className="focus-toolbar">
            <IconButton label="Switch project" onClick={() => go("projects")}><FolderGit2 /></IconButton>
            <IconButton label="Open project team" onClick={() => go("projects", "team")}><Users /></IconButton>
            <span />
            <IconButton label="Open project settings" onClick={() => go("settings")}><CircleHelp /></IconButton>
            <IconButton label="Open active project" onClick={() => go("projects")}><ArrowUpRight /></IconButton>
          </div>
          <div className="focus-body">
            <span className="project-emblem"><Layers3 strokeWidth={1.2} /></span>
            <h2>{selected?.name || "Create a project"}</h2>
            <p>{selected?.description || (selected ? "Gno.land developer workspace" : "Register your project with a Gno wallet.")}</p>
          </div>
          <div className="focus-shortcuts">
            <IconButton label="Packages" onClick={() => go("kit")}><Boxes /></IconButton>
            <IconButton label="Verify source" onClick={() => go("guard", "new")}><ScanLine /></IconButton>
            <IconButton label="Fund a bounty" onClick={() => go("bounties", "new")}><Plus /></IconButton>
            <IconButton label="Treasury" onClick={() => go("treasury")}><Wallet /></IconButton>
            <IconButton label="Activity and notifications" onClick={() => go("settings", "activity")}><Bell /></IconButton>
          </div>
        </section>

        <section className="panel details-panel">
          <Heading icon={<Braces />} title="Project details">
            <IconButton label="View full project" onClick={() => go("projects")}><ArrowRight /></IconButton>
          </Heading>
          <Details label="Network" value={sample ? "Gno Testnet" : config?.chainId || "Unconfigured"} icon={<Globe />} />
          <Details label="Project owner" value={selected ? short(selected.owner) : "—"} icon={<Users />} />
          <Details label="Deployment" value={sample ? sampleDeployments[selected?.id || ""] || "—" : verified[0]?.target || "—"} icon={<GitBranch />} />
          <Details label="Verification" value={sample ? "Scan published" : verified.length ? "Receipt published" : "No active receipt"} icon={<CircleCheck />} />
          <Details label="Bounty escrow" value={gnot(selectedBounties.reduce((sum, b) => sum + b.locked, 0)) + " GNOT"} icon={<ArrowDownLeft />} />
          <Details label="Last verification" value={sample ? "Nov 30, 2026 · 14:29 UTC" : verified[0] ? date(verified[0].created) : "—"} icon={<CalendarDays />} />
        </section>
      </aside>
    </div>
  </>;
}

function Details({ label, value, icon }: { label: string; value: string; icon: ReactNode }) {
  return <div className="details-row"><span className="details-icon">{icon}</span><span><small>{label}</small><strong>{value}</strong></span></div>;
}

function Progress({ name, icon, value, tone, facts }: { name: string; icon: ReactNode; value: number; tone: string; facts: string[][] }) {
  return <div className="readiness-row">
    <div className="readiness-title"><span className="details-icon">{icon}</span><strong>{name}</strong><span>{value}%</span></div>
    <div role="progressbar" aria-label={name} aria-valuenow={value} className={"track " + tone}><span style={{ width: value + "%" }} /></div>
    <div className="facts">{facts.map(([label, content]) => <span key={label}><small>{label}</small><strong>{content}</strong></span>)}</div>
  </div>;
}
