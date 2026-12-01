# Realm

Realm is an open-source Gno.land developer console for reusable contracts, reproducible verification, and funded open-source work. Open `/console?workspace=live` to use the configured chain or `/console?workspace=sample` to explore it with example data.

The public console runs on Onyx. Select chain ID `onyx-1` in Adena to connect a wallet. [Open Realm](https://realm-greyw0rks.vercel.app) · [Onyx deployment manifest](deployments/onyx-1.json)

## Run locally

Requirements include Go 1.25.9 or newer, Node.js 22, pnpm 12, PostgreSQL, Git, and a C compiler for building the Gno toolchain. The local chain uses Gno v1.8.0.

1. Install the web dependencies with `pnpm install --frozen-lockfile`.
2. Run `make toolchain`. Builds go under `.realm/`. Use `GNOROOT` and `GNO_BIN` to point at an existing matching toolchain.
3. Create a PostgreSQL database and export `REALM_DATABASE_URL` using its connection string.
4. Start `make chain`, `make api`, and `make web` in separate terminals.
5. Open `http://localhost:3049` and select **Open console**. To sign transactions, add `http://127.0.0.1:38657` to Adena using chain ID `dev` and select a funded local wallet. The gnoweb interface runs on `http://127.0.0.1:38888`.

For a production frontend build, set `REALM_API_URL` before `pnpm build` and `pnpm start --port 3049`. Set the Go API’s `REALM_PUBLIC_ORIGIN` to the exact origin people use for the console. It is embedded in wallet challenges. Use HTTPS for a hosted console.

## Developer workflow

- **Projects** registers an onchain project. Owners can issue and revoke maintainer and reviewer grants with optional expiry. Project governance snapshots the electorate for each proposal and records one ballot per voter.
- **Kit** includes 16 pure Gno libraries for permissions, governance, payments, historical state, and proof verification. Browse examples, imports, dependencies, source files, and onchain fingerprints. [Kit guide](docs/kit.md)
- **Guard** inspects a deployed package, a pinned public GitHub commit, or submitted source. It can hash the deployment and its onchain dependency graph at one block height. Save reports privately to a wallet session or publish their exact bytes for verification. Maintainership gates receipt publication and monitor configuration.
- **Bounties** funds fixed-price milestones with native GNOT. Contributors commit submission evidence. An authorized reviewer can pay an eligible contributor. Optional arbitration supports a partial payout and refund with a fixed resolution deadline.
- **Treasury** covers project vaults, native GNOT deposits, payment requests, distinct-wallet approvals, execution delays, and period spending limits. The bounty ledger shows balances and settlements and supports CSV export.
- **Project boards** let maintainers assign tasks to Gno addresses and reviewers or contributors move them through their permitted stages.
- **Organizations** manage wallet-bound invitations, owner and admin roles, verified project links, and organization audit history.
- **Integrations** send signed project events through a durable outbox. Configure the GitHub App to run Guard checks on linked repositories. [Integration setup](docs/integrations.md)
- **Activity** reads indexed onchain project, receipt, bounty, and governance events. The index records its last completed block in PostgreSQL and resumes there after a restart.

Browse ten contribution briefs with acceptance criteria and prefilled funding forms. A maintainer selects the reward and deadline when funding a brief. [Contribution bounties](https://realm-greyw0rks.vercel.app/bounties)

## Verification

Run `make test` for Go tests and TypeScript validation, and `make contracts` for Gno lint and tests. Run `pnpm build` for the production web build.

Use `make smoke-chain` in place of `make chain` to prefund three public deterministic development fixtures on the disposable node. With the API running, `make smoke` exercises wallet sessions, project registration, deployed Kit metadata, Guard fingerprints and receipts, native GNOT escrow, dispute settlement, governance ballots, and treasury approvals and budget enforcement. Use the fixture keys on disposable loopback chains.

Build the CLI with `make cli`. Example commands:

```sh
bin/realm kit list
bin/realm kit inspect delegation
bin/realm init my-realm gno.land/r/my-team/example/v1
PATH="$PWD/.realm/bin:$PATH" GNOROOT="$PWD/.realm/gno" \
  bin/realm guard test -dir contracts/p/access -target gno.land/p/realm/access/v1 -out /tmp/access-report.json
bin/realm verify /tmp/access-report.json <report-digest>
bin/realm bounties -api http://localhost:3049
```

Guard reports scope each rule and label local test evidence. The local test command runs the official Gno executable in a directory you select. The HTTP scanner parses uploaded Gno source and fetches read-only snapshots.

Set `REALM_OLLAMA_MODEL` to a model installed on your Ollama instance to enable optional report assistance. The API uses `http://127.0.0.1:11434` unless `REALM_OLLAMA_URL` is set. The model receives selected findings, source locations, and remediation notes from public reports.

## Shared networks

The [deployment guide](docs/deploy.md) covers namespace staging, source verification, Vercel and Neon hosting, Convex worker scheduling, and Docker Compose. Reports and metadata are content-addressed in PostgreSQL.

Review the [release status](docs/release-status.md) for the remaining production release criteria. The chain and public API references are in the [API guide](docs/api.md) and [OpenAPI document](docs/openapi.yaml).
