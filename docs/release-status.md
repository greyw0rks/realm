# Realm release status

| Release | Available in this codebase | Remaining release scope |
| --- | --- | --- |
| 1 · Hackathon | Console and landing page, Adena integration, project registry, Guard reports and CLI tests, verification receipts, native GNOT milestone escrow | Onyx publication and wallet-signed workflow on the public chain |
| 2 · Public beta | Public verification pages, pinned GitHub source reads, project roles, scheduled source and dependency checks, bounty ledger and CSV | GitHub App PR integration, organization workspaces, contributor profiles, and outbound notifications |
| 3 · Developer infrastructure | CLI and source SDKs, Kit and Treasury APIs, permissions builder, milestone arbitration, multisigner vault approvals, and namespace-aware deployment tooling | Published SDK distributions, signed webhook delivery, and external-package discovery |
| 4 · Mature platform | Ten pure Kit libraries, three tested templates, onchain governance, wallet-authorized project boards, private reports with explicit publication, optional Ollama report assistance, deployment monitoring, indexed Realm activity, and production container recipes | Organization identity and audit controls, private GitHub repositories, broader monitoring and integrations, reporting at scale, and hosted operations |

The Onyx namespace bundle contains ten stateless packages and five stateful realms. All 15 were uploaded and checked against source fingerprints on a disposable Gno v1.8.0 node. Onyx remains pending until the deployer has test GNOT and each package is live. The [deployment guide](deploy.md) describes the release manifest.

Production release criteria include independent review before mainnet custody, public network evidence, indexing recovery and load tests, a hosted console backed by an operational database, and adoption by external projects.
