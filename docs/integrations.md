# Organizations and integrations

## Organization roles

Open **Projects → Organizations** with a signed-in Gno wallet. The owner can invite admins and members, change roles, remove members, and transfer ownership to a current member. Admins can invite or remove members and manage project links. The owner and admins see recent organization activity.

Invitations expire after seven days and are usable once by the named wallet. Attaching a project requires both organization management access and current Gno ownership of the project. Organization changes and their audit entries are committed together in PostgreSQL. Gno project roles authorize receipts, deployments, and financial transactions.

## Signed webhooks

Enable signing with a deployment secret named `REALM_WEBHOOK_KEY`. Use 32 random bytes encoded as lowercase hex. Keep the same key across replicas so existing subscriptions can verify deliveries after a restart. A key rotation requires replacing the signing keys in receivers.

In **Projects → Integrations**, a maintainer can add a public HTTPS endpoint and copy its signing key when the subscription is created. Realm delivers indexed events for that project beginning with the next block. The console displays attempts and response status. Revocation cancels queued deliveries once applied. An HTTP request already in flight can still complete.

Every request has three headers.

- `X-Realm-Delivery` is a stable numeric delivery ID across retries.
- `X-Realm-Timestamp` is the Unix timestamp of the attempt.
- `X-Realm-Signature` is `sha256=` followed by a lowercase hex HMAC.

Decode the signing key from hex. Verify HMAC-SHA-256 over the UTF-8 bytes of `<timestamp>.<delivery-id>.` followed by the unmodified HTTP body. Compare the MAC in constant time, check timestamp freshness, and store processed delivery IDs to deduplicate. Acknowledge accepted delivery with a 2xx response after recording it durably.

Realm retries failed requests with increasing delays for up to six attempts. The outbox is written in the same transaction as indexed events. Workers use PostgreSQL leases to resume delivery after interruptions. Callbacks use direct TLS connections to public addresses. Redirect responses are recorded as failures.

## GitHub App

Register a GitHub App with the console URL as its homepage and `<console-origin>/api/github/events` as its webhook URL. Choose a webhook secret. Grant repository permissions **Contents read**, **Pull requests read**, and **Checks read and write**. Subscribe to **Pull request** events. Install the app on the repositories that should receive checks. [GitHub App registration](https://github.com/settings/apps/new)

Set these variables on the Go service and redeploy it.

- `REALM_GITHUB_APP_ID` and `REALM_GITHUB_APP_SLUG` identify the registration.
- `REALM_GITHUB_PRIVATE_KEY` contains the app's RSA PEM signing key.
- `REALM_GITHUB_WEBHOOK_SECRET` matches the GitHub registration.

A Gno project owner creates a repository proof in **Projects → Integrations**. Commit the returned code in `.github/realm-project` on the requested repository's default branch, then provide the installation ID. Realm verifies repository access and the proof before accepting deliveries. The installation ID is the number at the end of the GitHub installation settings URL. The proof is single-use and expires after one day. Remove the proof file after the connection becomes active.

Realm authenticates GitHub payloads before queuing a check. It inspects the configured Gno directory at the pull request's exact head commit with an installation-scoped token. GitHub receives a completed check with finding annotations. High-severity findings fail the check. Unavailable or unparsable packages receive a neutral result. Use Gno tests in the repository's CI for execution evidence.
