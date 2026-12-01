import type { Bounty, Project } from "../sdk/typescript";
import catalog from "../kit/catalog.json";

export type { Bounty, Project, Receipt } from "../sdk/typescript";

export type Page = "overview" | "projects" | "kit" | "guard" | "bounties" | "treasury" | "settings";
export const consolePages: { id: Page; label: string }[] = [
  { id: "overview", label: "Overview" }, { id: "projects", label: "Projects" },
  { id: "kit", label: "Kit" }, { id: "guard", label: "Guard" }, { id: "bounties", label: "Bounties" },
  { id: "treasury", label: "Treasury" },
];
export type Submission = { contributor: string; evidence: string };
export type Config = {
  chainId: string; network: string; rpc: string; web: string; namespace?: string;
  project: string; verify: string; bounties: string; governance: string; treasury: string; assistant: boolean; privateReports?: boolean;
  webhooks?: boolean; githubApp?: string;
};
export type Package = typeof catalog[number];
export type Finding = { rule: string; severity: string; file: string; line: number; message: string; remediation: string };
export type Report = {
  version: string; target: string; revision: string; sourceHash: string;
  findings: Finding[]; imports: string[]; scope: string[]; files: Record<string, string>;
  test?: { status: string; toolchain: string; output: string };
  deployment?: {
    chainId: string; height: number; genesisHash: string; sourceHash: string;
    matches: boolean; dependencies: Record<string, string>;
  };
};
export type Scan = { hash: string; report: Report; visibility?: "public" | "private" };
export type Terms = { description: string; acceptance: string; repository: string };
export type Activity = { title: string; detail: string; label: string; page: Page; tone: string };

export const projects: Project[] = [
  { id: "agora", name: "Agora Protocol", owner: "g1jg8m…vqf5", created: 0, description: "Onchain governance and shared treasury for Gno.land communities." },
  { id: "commons", name: "Commons Kit", owner: "g1us84…lj", created: 0, description: "Reusable membership and permissions for public goods projects." },
  { id: "loom", name: "Loom Registry", owner: "g1pk4z…n7fs", created: 0, description: "A public package registry and discovery layer." },
  { id: "atlas", name: "Atlas Escrow", owner: "g1twv5…2pr9", created: 0, description: "Milestones and accountable contributor payouts." },
];

const sampleBounties = [
  ["delegated-votes", "Add delegated voting tests", "agora", 450, 4],
  ["treasury-export", "Build a treasury activity export", "agora", 700, 7],
  ["launch-docs", "Write the contributor quickstart", "commons", 250, 9],
  ["package-search", "Improve package dependency search", "loom", 600, 13],
  ["milestone-views", "Add milestone views to gnoweb", "atlas", 450, 17],
] as const;
export const bounties: Bounty[] = sampleBounties.map(([id, title, project, amount, day]) => ({
  id, title, project, terms: "", funder: "", arbiter: "", amount: amount * 1_000_000,
  locked: amount * 1_000_000, paid: 0, refunded: 0, deadline: Date.UTC(2026, 11, day) / 1000, milestones: ["open"],
}));

export const packages: Package[] = catalog;

export function packagePath(module: Package, namespace = "realm") {
  return "gno.land/p/" + namespace + "/" + module.id + "/" + module.version;
}

export const sampleActivity: Activity[] = [
  { title: "Treasury verification published", detail: "Agora Protocol · 2 hours ago", label: "Guard", page: "guard", tone: "lilac" },
  { title: "Delegated voting bounty funded", detail: "Agora Protocol · Yesterday", label: "Bounties", page: "bounties", tone: "blue" },
  { title: "Access Control package added", detail: "Commons Kit · Nov 26", label: "Kit", page: "kit", tone: "peach" },
];

export function gnot(value: number | bigint): string {
  if (typeof value === "bigint") {
    const whole = new Intl.NumberFormat("en").format(value / 1_000_000n);
    const fraction = String(value % 1_000_000n).padStart(6, "0").replace(/0+$/, "");
    return fraction ? whole + "." + fraction : whole;
  }
  return new Intl.NumberFormat("en", { maximumFractionDigits: 6 }).format(value / 1_000_000);
}

export function micro(value: string) {
  if (!/^\d{1,13}(\.\d{1,6})?$/.test(value)) throw new Error("Enter GNOT with up to six decimal places.");
  const [integer, fraction = ""] = value.split(".");
  return BigInt(integer) * 1_000_000n + BigInt(fraction.padEnd(6, "0"));
}

export function short(value: string): string {
  return value.length < 18 ? value : value.slice(0, 9) + "…" + value.slice(-5);
}

export function date(timestamp: number): string {
  return new Intl.DateTimeFormat("en", { dateStyle: "medium", timeZone: "UTC" }).format(timestamp * 1000);
}

export function slug(value: string): boolean {
  return /^[a-z0-9][a-z0-9-]{0,47}$/.test(value) && !value.endsWith("-");
}
