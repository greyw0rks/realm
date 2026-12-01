# Realm Kit

Kit packages under `/p/` are stateless libraries. Their consumers own stored state, authenticate callers at their realm boundary, and persist returned values after successful checks. The libraries use native integer accounting and leave token transfers to stateful realms.

| Package | Purpose |
| --- | --- |
| `access` | Maintainer and reviewer roles with optional expiry |
| `delegation` | One-operation authorizations with an exclusive expiry, revocation, and a consumable allowance |
| `governance` | Quorum and approval thresholds over a fixed electorate |
| `treasury` | Period budgets and distinct-wallet approval sets |
| `timelock` | Delayed execution and exclusive expiry checks |
| `escrow` | Fixed-price milestone amounts and submission deadlines |
| `payments` | Weighted splits with deterministic rounding |
| `registry` | Issuer-bound digest history and compare-and-update semantics |
| `contributions` | Accepted contribution records and confirmed payout accounting |
| `validation` | Shared bounded identifiers, digests, and display text |
| `checkpoints` | Historical balances and voting power indexed by block height |
| `vesting` | Cliff and linear vesting with partial claims and full-width integer accounting |
| `ratelimit` | Capped token buckets for weighted operations |
| `nonces` | One-time request numbers in a 64-position replay window |
| `merkle` | Ordered SHA-256 proof verification for compact allowlists |
| `commitments` | Salted, domain-bound commitments for commit and reveal |

The repository uses paths such as `gno.land/p/realm/delegation/v1` under `gnodev`. For a shared network, use the exact versioned paths in that network's deployment manifest. The console shows the path, dependencies, examples, and source fingerprint for deployed releases.

## Use an expiring delegation

A consumer realm creates and stores `delegation.Grant` when a maintainer authorizes an operation. The following check belongs in the consumer's transaction handler. Use the authenticated account address and chain timestamp, and persist `updated` after a successful check.

```gno
updated, allowed := grant.Spend(actor, "review-payout", amount, now)
if !allowed {
    panic("grant does not authorize this payment")
}
grant = updated
```

Use `Grant.Revoke()` to disable the stored grant. `Allows` accepts a cost of zero for checking a non-spending operation. `Spend` requires a positive amount.

## Account for settlements

`payments.Split` returns one share per input weight. Amounts are in the smallest denomination, such as `ugnot`. Leftover units go to the first recipients in input order. Keep recipient order stable when you record payment terms.

`treasury.Budget.Spend` returns an updated period budget and leaves the original value available for inspection. Store the updated budget with the transfer in a single transaction. `treasury.ApprovalSet` snapshots its eligible addresses and counts each wallet once.

## Track versions and contributions

`registry.Entry.Append` checks the authenticated issuer and the expected current digest. Keep prior entries separately when you need the full version history. Use `contributions.New` to validate an evidence reference, and deduplicate work identifiers before adding confirmed payouts to contributor totals.

## Record snapshots and enforce limits

Store a `checkpoints.History` for each balance or voting-power record. `Set` updates the supplied history and replaces repeated writes in one block. `At` returns the most recent value at or before the requested height. Use a completed block for governance snapshots and use the chain height when writing checkpoints.

`vesting.New` takes the total amount in the asset's smallest unit and three timestamps on the same clock. Linear vesting accrues from the start, becomes claimable at the cliff, and settles exactly at the end. Keep the returned schedule with the beneficiary's transfer so both changes commit together.

Use a `ratelimit.Bucket` per subject or operation when costs should refill at fixed intervals. Keep a separate `nonces.Window` per authenticated subject and action scope. Authenticate the signed action before using its nonce, then save the returned window with the action.

## Verify claims and openings

`merkle.Leaf` hashes byte `0x00` followed by the canonical payload. `merkle.Parent` hashes `0x01` followed by the left and right 32-byte digests. Provide siblings from leaf to root and the leaf's position in the ordered tree. The consuming realm controls the accepted root and any claim state.

`commitments.Commit` hashes the UTF-8 bytes of `realm-kit/commitment/v1`, one zero byte, the domain's byte length as an unsigned big-endian 64-bit integer, the domain bytes, the 32-byte salt, and the payload. Bind the domain to the accepting realm, round, and wallet. Generate the salt offchain and disclose it with the payload during reveal.

Run `make contracts` with the pinned Gno toolchain to check every module. The tests cover time boundaries, incorrect scope, allowance exhaustion, invalid proof metadata, rounding, duplicate approvals, and period resets.

## Start with a tested template

```sh
make cli
bin/realm kit templates
bin/realm init -template payment-plan ./payouts gno.land/p/myteam/payouts/v1
```

The CLI includes `delegated-action` for a scoped allowance and execution window, `payment-plan` for capped weighted splits, and `release-vote` for quorum-gated changes to a versioned record. Each template includes Gno tests. Set `REALM_NAMESPACE` to the published Kit namespace before scaffolding for a shared network. In local development, use the default `realm` namespace and a Gno workspace containing the Kit source. `make templates` generates and tests all three with the same CLI.
