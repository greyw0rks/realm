# Deploy Realm

## Build and verify a contract bundle

Use Python 3.11 or newer and the Gno v1.8.0 toolchain from `make toolchain`. Onyx uses chain ID `onyx-1`, RPC `https://rpc.onyx.testnets.gno.land`, and an address-based namespace. Fund the release wallet with test GNOT for package fees and any chain storage deposits. [Onyx faucet](https://onyx.testnets.gno.land/faucet)

```sh
export GNOROOT="$PWD/.realm/gno"
export PATH="$PWD/.realm/bin:$PATH"
export REALM_NAMESPACE="<deployer-gno-address>/realm"
python3 scripts/deploy-gno.py prepare --namespace "$REALM_NAMESPACE" --out .realm/onyx-bundle
(cd .realm/onyx-bundle && gno lint ./... && gno test ./...)
python3 scripts/deploy-gno.py deploy \
  --plan .realm/onyx-bundle/plan.json \
  --key realm-onyx --key-home "$DEPLOYER_KEY_HOME" --password-file "$DEPLOYER_PASSWORD_FILE"
python3 scripts/deploy-gno.py verify --plan .realm/onyx-bundle/plan.json
```

Keep the release key home and password file outside tracked files. For a disposable rehearsal, use a funded test fixture and provide `--chain-id dev --rpc http://127.0.0.1:<port>` to the deploy and verify commands.

The script rewrites package and import paths, submits packages in dependency order, and records an anchor block, upload transaction hashes, and deployed source fingerprints. A package in the `inert` state is waiting for activation. You can resume with the same plan after it becomes live. Each release manifest entry becomes `verified` after the script reads and hashes the actual deployed source. Use a new versioned path for a source change after publication.

## Serve the console on HTTPS

Point the console hostname at a host with Docker Compose and ports 80 and 443 available. From the release manifest, set the Gno namespace and trusted anchor. Put the following environment variables in an operator-managed environment or local `.env` file.

```ini
REALM_HOST=realm.example.com
REALM_DB_PASSWORD=<random-hex-password>
REALM_NAMESPACE=<deployer-gno-address>/realm
REALM_ANCHOR_HEIGHT=<manifest-anchor-height>
REALM_ANCHOR_HASH=<manifest-anchor-hash>
```

Run `docker compose config -q` and `docker compose up -d --build`. Compose starts PostgreSQL, the Go API with its background workers, the standalone Next.js console, and Caddy with TLS termination. Onyx is the default chain. Set `REALM_RPC`, `REALM_GNOWEB`, `REALM_CHAIN_ID`, and `REALM_NETWORK` explicitly for another network. Individual contract path overrides are available to the Go service as `REALM_PROJECT_PATH`, `REALM_VERIFY_PATH`, `REALM_BOUNTIES_PATH`, `REALM_GOVERNANCE_PATH`, and `REALM_TREASURY_PATH`.

Check `/api/health`, `/api/config`, and `/api/kit/delegation` from the public origin. Try a funded transaction on the target chain with Adena switched to the configured chain ID. The API needs the exact HTTPS origin for its signed wallet challenge. Back up the PostgreSQL database separately from the app containers and rehearse restoring the backup before a production rollout.
