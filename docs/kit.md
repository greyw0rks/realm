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

Run `make contracts` with the pinned Gno toolchain to check every module. The tests cover time boundaries, incorrect scope, allowance exhaustion, invalid proof metadata, rounding, duplicate approvals, and period resets.

## Start with a tested template

```sh
make cli
bin/realm kit templates
bin/realm init -template payment-plan ./payouts gno.land/p/myteam/payouts/v1
```

The CLI includes `delegated-action` for a scoped allowance and execution window, `payment-plan` for capped weighted splits, and `release-vote` for quorum-gated changes to a versioned record. Each template includes Gno tests. Set `REALM_NAMESPACE` to the published Kit namespace before scaffolding for a shared network. In local development, use the default `realm` namespace and a Gno workspace containing the Kit source. `make templates` generates and tests all three with the same CLI.
