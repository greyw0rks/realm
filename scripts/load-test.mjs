import { performance } from "node:perf_hooks";
import { parseArgs } from "node:util";
import { writeFile } from "node:fs/promises";

const { values } = parseArgs({
  options: {
    url: { type: "string", default: "http://localhost:3049" },
    requests: { type: "string", default: "180" },
    concurrency: { type: "string", default: "6" },
    "p95-ms": { type: "string", default: "1800" },
    "error-percent": { type: "string", default: "1" },
    project: { type: "string" },
    "chain-id": { type: "string" },
    out: { type: "string" },
  },
});

const base = new URL(values.url);
if (!["http:", "https:"].includes(base.protocol) || base.pathname !== "/" || base.username || base.password || base.search || base.hash) {
  throw new Error("Provide an HTTP(S) origin");
}
const count = positiveInteger("requests");
const concurrency = Math.min(count, positiveInteger("concurrency"));
const latencyBudget = positiveInteger("p95-ms");
const failureBudget = Number(values["error-percent"]);
if (!Number.isFinite(failureBudget) || failureBudget < 0 || failureBudget > 100) {
  throw new Error("error-percent must be between 0 and 100");
}
if (values.project && !/^[a-z0-9][a-z0-9-]{0,47}$/.test(values.project)) {
  throw new Error("Invalid project ID");
}

const routes = [
  "/", "/api/config", "/api/health", "/api/kit", "/api/kit/delegation",
  "/api/projects", "/api/bounties", "/api/activity",
];
if (values.project) routes.push("/api/projects/" + values.project + "/treasury");

function positiveInteger(key) {
  const value = Number(values[key]);
  if (!Number.isSafeInteger(value) || value < 1) throw new Error(key + " must be a positive integer");
  return value;
}

async function request(route) {
  const started = performance.now();
  let status = 0;
  let issue = "";
  try {
    const response = await fetch(new URL(route, base), {
      redirect: "manual",
      signal: AbortSignal.timeout(8000),
      headers: { "User-Agent": "Realm release load test" },
    });
    status = response.status;
    if (route.startsWith("/api/")) {
      const type = response.headers.get("content-type") || "";
      if (!type.startsWith("application/json")) throw new Error("expected JSON");
      const data = await response.json();
      if (route === "/api/config" && values["chain-id"] && data.chainId !== values["chain-id"]) {
        throw new Error("unexpected chain ID");
      }
    } else {
      await response.arrayBuffer();
    }
    if (!response.ok) issue = "HTTP " + status;
  } catch (error) {
    issue = error instanceof Error ? error.message : "request failed";
  }
  return { route, status, issue, duration: performance.now() - started };
}

for (const route of routes) {
  const warmup = await request(route);
  if (warmup.issue) console.error("Warm-up", route, warmup.issue);
}

let next = 0;
const results = [];
const started = performance.now();
await Promise.all(Array.from({ length: concurrency }, async () => {
  for (;;) {
    const index = next++;
    if (index >= count) return;
    results.push(await request(routes[index % routes.length]));
  }
}));

function summarize(items) {
  const durations = items.map(item => item.duration).sort((a, b) => a - b);
  const percentile = score => Math.round(durations[Math.ceil(durations.length * score) - 1]);
  const errors = items.filter(item => item.issue);
  const issues = {};
  for (const item of errors) issues[item.issue] = (issues[item.issue] || 0) + 1;
  return {
    requests: items.length, errors: errors.length, p50Ms: percentile(.50), p95Ms: percentile(.95),
    p99Ms: percentile(.99), issues,
  };
}

const report = {
  origin: base.origin, chainId: values["chain-id"] || null, timestamp: new Date().toISOString(),
  concurrency, seconds: Math.round((performance.now() - started) / 10) / 100,
  summary: summarize(results),
  routes: Object.fromEntries(routes.map(route => [route, results.filter(item => item.route === route)])
    .filter(([, items]) => items.length).map(([route, items]) => [route, summarize(items)])),
  budgets: { p95Ms: latencyBudget, errorPercent: failureBudget },
};
report.pass = report.summary.p95Ms <= latencyBudget && 100 * report.summary.errors / count <= failureBudget;
const output = JSON.stringify(report, null, 2) + "\n";
process.stdout.write(output);
if (values.out) await writeFile(values.out, output);
if (!report.pass) process.exitCode = 1;
