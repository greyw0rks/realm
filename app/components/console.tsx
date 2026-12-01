"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowUpRight, Bell, Search, Settings2, Wallet, X } from "lucide-react";
import { Dashboard, IconButton } from "./dashboard";
import { BountyView } from "./bounties";
import { GuardView, KitView, ProjectView, SettingsView, TreasuryView } from "./views";
import { Organizations } from "./organizations";
import { Wordmark } from "./wordmark";
import type { Bounty, Config, Page, Project, Receipt } from "../data";
import { bounties as exampleBounties, consolePages as pages, projects as exampleProjects, short } from "../data";
import { connect, request, transact } from "../wallet";

export type Workspace = {
  sample: boolean;
  selected?: Project;
  config?: Config;
  address: string;
  busy: boolean;
  go: (page: Page, action?: string) => void;
  run: (operation: () => Promise<string | void>) => Promise<boolean>;
  tx: (realm: "project" | "verify" | "bounties" | "governance" | "treasury", func: string, args: string[], send?: string) => Promise<string>;
};

type Location = { page: Page; action: string };

function locationState(): Location {
  const [id, action = ""] = window.location.hash.slice(1).split("/");
  const page = [...pages.map(item => item.id), "settings"].includes(id) ? id as Page : "overview";
  return { page, action };
}

export function Console() {
  const [view, setView] = useState<Location>({ page: "overview", action: "" });
  const [sample, setSample] = useState(true);
  const [config, setConfig] = useState<Config>();
  const [address, setAddress] = useState("");
  const [selectedID, setSelectedID] = useState("agora");
  const [liveProjects, setLiveProjects] = useState<Project[]>([]);
  const [liveBounties, setLiveBounties] = useState<Bounty[]>([]);
  const [receipts, setReceipts] = useState<Receipt[]>([]);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ text: string; error?: boolean }>();
  const [search, setSearch] = useState("");
  const [revision, setRevision] = useState(0);
  const dialog = useRef<HTMLDialogElement>(null);
  const working = useRef(false);

  useEffect(() => {
    function read() { setView(locationState()); }
    read();
    window.addEventListener("hashchange", read);
    return () => window.removeEventListener("hashchange", read);
  }, []);

  const go = useCallback((page: Page, action = "") => {
    setView({ page, action });
    setNotice(undefined);
    window.location.hash = page + (action ? "/" + action : "");
    window.scrollTo(0, 0);
  }, []);

  const projects = sample ? exampleProjects : liveProjects;
  const bounties = sample ? exampleBounties : liveBounties;
  const selected = projects.find(p => p.id === selectedID) || projects[0];

  useEffect(() => {
    if (sample || !selected) return;
    let current = true;
    request<Receipt[]>("projects/" + selected.id + "/receipts").then(data => {
      if (current) setReceipts(data);
    }).catch(error => { if (current) setNotice({ text: error.message, error: true }); });
    return () => { current = false; };
  }, [sample, selected, revision]);

  const refresh = useCallback(async () => {
    const [projectRecords, bountyRecords] = await Promise.all([request<Project[]>("projects"), request<Bounty[]>("bounties")]);
    setLiveProjects(projectRecords);
    setLiveBounties(bountyRecords);
    setRevision(value => value + 1);
  }, []);

  const run = useCallback(async (operation: () => Promise<string | void>) => {
    if (working.current) return false;
    working.current = true;
    setBusy(true);
    setNotice(undefined);
    try {
      const message = await operation();
      if (message) setNotice({ text: message });
      return true;
    } catch (error) {
      setNotice({ text: error instanceof Error ? error.message : "Realm could not complete the operation.", error: true });
      return false;
    } finally {
      working.current = false;
      setBusy(false);
    }
  }, []);

  const openLive = useCallback(async () => {
    const live = await request<Config>("config");
    await refresh();
    setConfig(live);
    setReceipts([]);
    setSelectedID("");
    setSample(false);
    const previous = await request<{ address: string }>("auth/me").catch(() => null);
    setAddress(previous?.address || "");
    return live;
  }, [refresh]);

  useEffect(() => {
    const mode = new URLSearchParams(window.location.search).get("workspace");
    if (mode === "live" || (mode !== "sample" && process.env.NEXT_PUBLIC_REALM_DEFAULT_WORKSPACE === "live")) {
      void run(async () => { await openLive(); });
    }
  }, [run, openLive]);

  const tx: Workspace["tx"] = async (realm, func, args, send) => {
    if (sample || !config || !address) throw new Error("Open the live workspace and connect a wallet first.");
    const hash = await transact(config, address, config[realm], func, args, send);
    try {
      await refresh();
    } catch {
      return "Wallet submitted the transaction. Reload the workspace to check chain status.";
    }
    return hash ? "Transaction submitted · " + short(hash) : "Transaction submitted. Workspace refreshed.";
  };

  const workspace: Workspace = { sample, selected, config, address, busy, go, run, tx };
  const topics = [...pages, { id: "settings" as Page, label: "Settings" }];
  const query = search.trim().toLowerCase();
  const matchingProjects = projects.filter(p => p.name.toLowerCase().includes(query));
  const matchingPages = topics.filter(p => p.label.toLowerCase().includes(query));

  function onWallet() {
    if (address && !sample) {
      go("settings");
      return;
    }
    void run(async () => {
      const live = sample || !config ? await openLive() : config;
      setAddress(await connect(live));
      return "Wallet connected.";
    });
  }

  return <main className="console">
    <a className="pill skip-link" href="#workspace-content">Skip to workspace</a>
    <header className="topbar">
      <Wordmark />
      <nav className="main-nav" aria-label="Main navigation">
        {pages.map(item => <button key={item.id} aria-current={view.page === item.id ? "page" : undefined} onClick={() => go(item.id)}>{item.label}</button>)}
      </nav>
      <div className="top-actions">
        <IconButton label="Search workspace" onClick={() => { setSearch(""); dialog.current?.showModal(); }}><Search /></IconButton>
        <IconButton label="Activity and notifications" onClick={() => go("settings", "activity")}><Bell /></IconButton>
        <IconButton label="Workspace settings" onClick={() => go("settings")}><Settings2 /></IconButton>
        <button className="wallet-button" onClick={onWallet} disabled={busy}><Wallet /><span>{address && !sample ? short(address) : busy ? "Working…" : "Connect"}</span></button>
      </div>
    </header>
    <div className="console-body" id="workspace-content">
      {notice && <div className={"notice " + (notice.error ? "error" : "ok")} role={notice.error ? "alert" : "status"}>{notice.text}</div>}
      {view.page === "overview" && <Dashboard sample={sample} projects={projects} bounties={bounties} receipts={receipts}
        selected={selected} config={config} go={go} select={id => { setReceipts([]); setSelectedID(id); }} />}
      {view.page === "projects" && view.action === "organizations" && <Organizations key={address} workspace={workspace} />}
      {view.page === "projects" && view.action !== "organizations" && <ProjectView workspace={workspace} items={projects} action={view.action} select={id => { setReceipts([]); setSelectedID(id); }} nextPage={sample ? undefined : async () => {
        const next = await request<Project[]>("projects?offset=" + liveProjects.length);
        setLiveProjects(items => [...items, ...next.filter(item => !items.some(prev => prev.id === item.id))]);
        return next.length ? "Loaded more projects." : "All projects are shown.";
      }} />}
      {view.page === "kit" && <KitView workspace={workspace} />}
      {view.page === "guard" && <GuardView key={selected?.id || "none"} workspace={workspace} receipts={receipts} />}
      {view.page === "bounties" && <BountyView workspace={workspace} items={bounties} action={view.action} />}
      {view.page === "treasury" && <TreasuryView bounties={bounties} workspace={workspace} />}
      {view.page === "settings" && <SettingsView workspace={workspace} activity={view.action === "activity"} receipts={receipts} items={bounties} connectWallet={onWallet}
        check={() => run(async () => { await openLive(); return "Live workspace connected."; })}
        preview={() => { setSample(true); setSelectedID("agora"); setReceipts([]); setNotice(undefined); }}
        signOut={() => run(async () => { await request("auth/logout", {}); setAddress(""); return "Signed out."; })} />}
    </div>

    <dialog ref={dialog} className="dialog" aria-labelledby="workspace-search">
      <div className="panel-heading"><div className="heading-label"><span className="ink-icon"><Search /></span><h2 id="workspace-search">Search workspace</h2></div>
        <IconButton label="Close search" onClick={() => dialog.current?.close()}><X /></IconButton></div>
      <input type="search" value={search} onChange={e => setSearch(e.target.value)} autoFocus placeholder="Search pages or projects…" aria-label="Search pages or projects" />
      <div className="row-list">
        {matchingPages.slice(0, 4).map(item => <button className="record-row" key={item.id} onClick={() => { dialog.current?.close(); go(item.id); }}>
          <span><strong>{item.label}</strong><small>Page</small></span><ArrowUpRight /></button>)}
        {matchingProjects.slice(0, 4).map(item => <button className="record-row" key={item.id} onClick={() => {
          dialog.current?.close(); setSelectedID(item.id); go("projects");
        }}><span><strong>{item.name}</strong><small>Project</small></span><ArrowUpRight /></button>)}
        {!matchingPages.length && !matchingProjects.length && <p className="muted empty-inline">No pages or projects match your search.</p>}
      </div>
    </dialog>
  </main>;
}
