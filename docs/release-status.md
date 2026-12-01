# Realm release status

| Release | Available in this codebase | Remaining release scope |
| --- | --- | --- |
| 1 · Hackathon | Console and landing page, Adena integration, project registry, Guard reports and CLI tests, verification receipts, native GNOT milestone escrow, and public Onyx deployment | Complete a contributor payout with a browser wallet on Onyx |
| 2 · Public beta | Public verification pages, project roles, scheduled source and dependency checks, organization workspaces, audit history, GitHub App PR checks, and bounty ledger | Add contributor profiles and notification channels |
| 3 · Developer infrastructure | CLI and source SDKs, Kit and Treasury APIs, permissions builder, milestone arbitration, multisigner vault approvals, namespace-aware deployment, and signed webhooks | Publish SDK distributions and expand external-package discovery |
| 4 · Mature platform | Sixteen pure Kit libraries, three tested templates, ten contribution briefs, onchain governance, project boards, private reports, indexed activity, and a hosted Onyx console with PostgreSQL and scheduled workers | Broader enterprise controls and integrations, sustained load and recovery exercises, independent financial review, and external adoption |

The public Onyx deployment contains sixteen stateless packages and five stateful realms. Each package matched the staged source fingerprint. The hosted Go API accepted a signed Onyx wallet session, saved an organization and onchain project link, and stored a matching Guard artifact. The onchain receipt triggered a webhook that was verified at an HTTPS receiver. [Onyx manifest](../deployments/onyx-1.json) · [Public verification receipt](https://realm-greyw0rks.vercel.app/receipts/realm/e22bc010fd7a43daa5d84ae2088cc298a95cafbec641d1b647a5c50cfc0d41ba)

The hosted read test completed 270 requests at eight concurrent clients with zero errors, 453 ms p95, and 720 ms p99. The workload included public pages, chain reads, and PostgreSQL-backed activity. [Load report](../deployments/onyx-load.json)

The Realm Guard App is installed on the Realm repository and connected to the Onyx project. The release pull request records GitHub checks against its exact head commit. [Realm Guard check](https://github.com/greyw0rks/realm/pull/1/checks)
