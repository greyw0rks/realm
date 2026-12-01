export class RealmClient {
  constructor(private readonly origin = "", private readonly transport: typeof fetch = globalThis.fetch.bind(globalThis)) {}

  async request<T>(path: string, body?: object): Promise<T> {
    const response = await this.transport(this.origin.replace(/\/$/, "") + "/api/" + path, body ? {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    } : { cache: "no-store" });
    let result;
    try {
      result = await response.json();
    } catch {
      throw new Error("The Realm API returned an invalid response.");
    }
    if (!response.ok) throw new Error(result.error || "Realm could not complete this request.");
    return result as T;
  }

  projects(offset = 0) {
    return this.request<Project[]>("projects?offset=" + offset);
  }

  bounties(offset = 0) {
    return this.request<Bounty[]>("bounties?offset=" + offset);
  }

  receipt(project: string, hash: string) {
    return this.request<Receipt>("projects/" + encodeURIComponent(project) + "/receipts/" + encodeURIComponent(hash));
  }

  kit() {
    return this.request<{ namespace: string; modules: KitModule[] }>("kit");
  }

  kitSource(module: string) {
    return this.request<KitSource>("kit/" + encodeURIComponent(module));
  }

  treasury(project: string, offset = 0) {
    return this.request<TreasuryOverview>("projects/" + encodeURIComponent(project) + "/treasury?offset=" + offset);
  }
}

export type Project = { id: string; name: string; owner: string; created: number; description?: string };
export type Bounty = {
  id: string; project: string; title: string; terms: string; funder: string; arbiter: string;
  amount: number; locked: number; paid: number; refunded: number; deadline: number;
  milestones: string[];
};
export type Receipt = { project: string; report: string; source: string; target: string; publisher: string; created: number; revoked: boolean };
export type KitModule = {
  id: string; name: string; category: string; description: string; usage: string; dependencies: string[]; version: string;
};
export type KitSource = { path: string; source: string; sourceHash: string; height: number };
export type Vault = { available: string; remaining: number; limit: number; period: number; delay: number; required: number; reviewers: string[] };
export type Payment = { id: string; creator: string; recipient: string; amount: number; digest: string; deadline: number; approvals: string[]; status: string; opens: number };
export type TreasuryOverview = { vault: Vault | null; payments: Payment[] };
