# Realm API

The console forwards `/api/*` to the Go service. List endpoints return up to 20 records and accept `?offset=20`. Projects, receipts, ballots, and escrow balances are read from the configured Gno node.

| Method and path | Result |
| --- | --- |
| `GET /api/health` | Current chain ID, block height, and chain anchor hash |
| `GET /api/config` | Configured network, RPC, explorer, and contract paths |
| `GET /api/activity` | Indexed events, counts, indexed block range, and current chain head |
| `GET /api/kit` | Built-in Kit metadata and its configured namespace |
| `GET /api/kit/{id}` | Deployed source, SHA-256 source fingerprint, package path, and block height |
| `GET /api/organizations` | Organizations visible to the signed-in wallet |
| `GET /api/organizations/{id}` | Membership, project links, and activity visible to this role |
| `GET /api/projects` | Registered projects |
| `GET /api/projects/{id}` | Project ownership record |
| `GET /api/projects/{id}/access?address={wallet}` | Current onchain role |
| `GET /api/projects/{id}/receipts` | Project verification receipts |
| `GET /api/projects/{id}/receipts/{hash}` | One receipt |
| `GET /api/projects/{id}/monitors` | Deployment monitor state |
| `GET /api/projects/{id}/proposals` | Governance proposals and ballot totals |
| `GET /api/projects/{id}/voters` | Current electorate |
| `GET /api/projects/{id}/treasury` | Public vault policy and up to 20 payment requests at one block height |
| `GET /api/projects/{id}/webhooks` | Webhook subscriptions and delivery history for project maintainers |
| `GET /api/projects/{id}/github` | Connected repository and recent check jobs for project maintainers |
| `GET /api/bounties` | Bounty metadata and settlement totals in ugnot |
| `GET /api/bounties/{id}` | Bounty and milestone states |
| `GET /api/bounties/{id}/submissions?milestone=1` | Submission evidence references |
| `GET /api/reports/{hash}` | Parsed Guard report and its digest |
| `GET /api/artifacts/{kind}/{hash}` | Original bytes used for the digest |

For writes, sign in by posting a wallet address to `/api/auth/challenge`. Submit the returned nonce, a compressed secp256k1 key in Base64, and an Adena arbitrary-data signature to `/api/auth/session` as `nonce`, `publicKey`, and `signature`. The server issues an HTTP-only session cookie. The session permits analysis and metadata writes. The wallet signs Gno transactions separately.

Authenticated endpoints include `POST /api/guard/scan`, `POST /api/artifacts/terms`, `POST /api/artifacts/evidence`, and `POST /api/projects/{id}/monitors`. Use `POST /api/auth/logout` with an empty JSON object to revoke the active session.

The console requests private Guard scans by default. API callers can set `visibility` to `private` or `public`. Existing integrations that omit it still create public artifacts. A wallet session can list its saved reports at `GET /api/guard/reports`, read details at `GET /api/guard/reports/{hash}`, and download the original bytes at `GET /api/guard/reports/{hash}/artifact`. The same wallet can publish the bytes with `POST /api/guard/reports/{hash}/publish` and `{"confirm":true}`. Published bytes are available to anyone with the digest. Receipt pages, monitoring, and the optional model use the public artifact.

A project treasury returns `vault: null` before the owner configures one. The vault's `available` field is a decimal string in ugnot and can span the signed 64-bit range. `remaining`, `limit`, and each payment `amount` are numeric ugnot values within the spending policy's range. Payment approvals list the signing addresses. Payment deadlines and execution times are Unix seconds.

Use `GET /api/projects/{id}/tasks` to list tasks visible to the wallet. Maintainers create tasks with `POST /api/projects/{id}/tasks`. Move an existing task with `POST /api/projects/{id}/tasks/{task}` and provide its current `version` and desired `stage`. Updates with a stale version return HTTP 409.

When the operator enables a model, `POST /api/guard/assistant` accepts a stored public report `hash` and an `intent` of `summary`, `remediation`, or `tests`.

Create an organization with `POST /api/organizations` and `id` and `name`. Issue invitations at `POST /api/organizations/{id}/invites` with `wallet` and `role`. The invited wallet accepts at `POST /api/organizations/accept` with `token`. Update a member at `POST /api/organizations/{id}/members/{wallet}` with `role` set to `member`, `admin`, `owner`, or `remove`. Link or unlink a project at `POST /api/organizations/{id}/projects/{project}` using the boolean `attached`.

Install a project webhook at `POST /api/projects/{id}/webhooks` with `url` and revoke it at `POST /api/projects/{id}/webhooks/{hook}/revoke` with an empty object. GitHub connection endpoints end in `/github/start`, `/github/activate`, and `/github/disconnect`. The start request accepts `repository`, `directory`, and `target`. Activation uses the decimal installation ID as the string `installation`. [Integrations guide](integrations.md)

Source check results describe specific Gno patterns and include remediation ideas. Deployments are compared using the bytes returned by `vm/qfile`. Gno standard libraries and offchain source outside the submitted package are outside the dependency snapshot.
