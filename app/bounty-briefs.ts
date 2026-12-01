export type BountyBrief = {
  id: string;
  title: string;
  area: string;
  description: string;
  acceptance: string[];
};

export const bountyRepository = "https://github.com/greyw0rks/realm";

export const bountyBriefs: BountyBrief[] = [
  {
    id: "kit-package-publisher",
    title: "Publish Gno packages from the console",
    area: "Kit",
    description: "Build a wallet-signed Onyx publishing flow for pure Gno packages. Show developers the exact namespace, source bundle, transaction fee, and resulting package path.",
    acceptance: [
      "Reject mismatched module paths and invalid package layouts before requesting wallet authorization.",
      "Publish a sample package to a wallet-owned Onyx namespace and verify its source fingerprint through RPC.",
      "After a timeout or page refresh, reconcile the transaction before offering a retry.",
    ],
  },
  {
    id: "external-kit-registry",
    title: "Index community Gno packages in Realm Kit",
    area: "Kit",
    description: "Let maintainers submit already-published pure packages for discovery. Display each package’s exact Onyx path, dependency references, source fingerprint, and provenance.",
    acceptance: [
      "Confirm that each submitted path is live and attribute it to the onchain publisher.",
      "Support search and filtering without duplicating records for the same chain and package path.",
      "Demonstrate discovery of a package published outside the Realm namespace.",
    ],
  },
  {
    id: "snapshot-voting-example",
    title: "Build a snapshot voting realm with Kit",
    area: "Governance",
    description: "Create a runnable example that imports Checkpoints and Governance, records voting power, and pins each proposal to a completed block.",
    acceptance: [
      "Document how to run the example with gnodev and the published Kit import paths.",
      "Verify that power recorded after a proposal’s snapshot leaves its electorate and tally unchanged.",
      "Cover same-block checkpoint replacement, duplicate ballots, and quorum boundaries in Gno tests.",
    ],
  },
  {
    id: "vesting-payout-example",
    title: "Build a GNOT vesting payout example",
    area: "Treasury",
    description: "Show how a Gno realm can compose Kit’s Vesting library with native GNOT transfers and one authenticated beneficiary per schedule.",
    acceptance: [
      "Use a funded disposable chain to demonstrate a cliff, partial claims, and exact final settlement.",
      "Check beneficiary authorization and verify that a rejected transfer preserves the claimable balance.",
      "Publish a runnable example and document the schedule’s units, clock, and rounding rules.",
    ],
  },
  {
    id: "sdk-release-pipeline",
    title: "Publish versioned TypeScript and Go SDK releases",
    area: "Developer tools",
    description: "Set up reproducible SDK builds so external projects can use Realm’s Kit, receipt, and bounty APIs from a tagged release.",
    acceptance: [
      "Install each SDK version in a clean project and run working Kit and receipt lookup examples.",
      "Generate release artifacts from a Git tag with repeatable CI build instructions.",
      "Document compatible API versions, pagination, timeouts, and error handling.",
    ],
  },
  {
    id: "organization-invite-management",
    title: "Add pending invitation management",
    area: "Organizations",
    description: "Give organization managers a view of outstanding wallet invitations with expiry and revocation, so access can be withdrawn before acceptance.",
    acceptance: [
      "Show the invited wallet, role, issuer, and expiry to authorized managers without displaying the code again.",
      "Apply owner and admin permissions to revocations and record the actor in the organization audit history.",
      "Test that concurrent acceptance and revocation produce one consistent outcome.",
    ],
  },
  {
    id: "verified-contributor-profiles",
    title: "Show verified contributor earnings and work",
    area: "Bounties",
    description: "Build a public contributor page that links accepted work to confirmed GNOT payouts and their bounty evidence.",
    acceptance: [
      "Count direct and arbitrated payouts, and exclude refunded funds from contributor totals.",
      "Link each entry to its milestone and chain transaction evidence.",
      "Verify that reindexing preserves the same contribution counts and payout totals.",
    ],
  },
  {
    id: "webhook-receiver-sdk",
    title: "Ship a TypeScript signed webhook receiver",
    area: "Integrations",
    description: "Package a receiver example that verifies Realm’s signature over the original request body and processes retries safely.",
    acceptance: [
      "Check the signature, timestamp, and stable delivery ID before exposing a parsed event.",
      "Demonstrate durable deduplication with a real Realm event and a repeated delivery in a disposable environment.",
      "Include tests for altered bodies, expired timestamps, and failures before acknowledgment.",
    ],
  },
  {
    id: "guard-multi-package-checks",
    title: "Review multiple Gno packages in one pull request",
    area: "Guard",
    description: "Extend the GitHub App so a maintainer can configure several package directories per repository and receive one combined check for each PR revision.",
    acceptance: [
      "Read every configured package from the same pinned head commit and identify its directory in the check output.",
      "Report inaccessible packages separately while retaining results for the packages that could be read.",
      "Respect the GitHub annotation limit and cover delivery retries with provider fixtures.",
    ],
  },
  {
    id: "index-recovery-rehearsal",
    title: "Automate index recovery and replay verification",
    area: "Operations",
    description: "Build a repeatable rehearsal that interrupts the Realm indexer during block processing and measures how it catches up after restart.",
    acceptance: [
      "Replay an empty-block gap plus project, receipt, and bounty events on a disposable Gno chain.",
      "Inject a failed RPC page and check that the index resumes at the first unprocessed block.",
      "Verify that recovery preserves event totals, keeps one outbox record per event and subscription, and reports catch-up time.",
    ],
  },
];
