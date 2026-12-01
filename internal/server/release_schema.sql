CREATE TABLE IF NOT EXISTS realm_organizations (
    anchor text NOT NULL, id text NOT NULL, name text NOT NULL, owner text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (anchor, id)
);
CREATE TABLE IF NOT EXISTS realm_org_members (
    anchor text NOT NULL, org text NOT NULL, wallet text NOT NULL,
    role text NOT NULL CHECK (role IN ('admin','member')),
    PRIMARY KEY (anchor, org, wallet),
    FOREIGN KEY (anchor, org) REFERENCES realm_organizations(anchor, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS realm_org_members_wallet ON realm_org_members(anchor, wallet, org);
CREATE TABLE IF NOT EXISTS realm_org_invites (
    anchor text NOT NULL, org text NOT NULL, wallet text NOT NULL,
    issuer text NOT NULL, role text NOT NULL CHECK (role IN ('admin','member')),
    token_hash text NOT NULL UNIQUE, expires_at timestamptz NOT NULL,
    PRIMARY KEY (anchor, org, wallet),
    FOREIGN KEY (anchor, org) REFERENCES realm_organizations(anchor, id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS realm_org_projects (
    anchor text NOT NULL, org text NOT NULL, project text NOT NULL,
    PRIMARY KEY (anchor, project),
    FOREIGN KEY (anchor, org) REFERENCES realm_organizations(anchor, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS realm_org_projects_org ON realm_org_projects(anchor, org, project);
CREATE TABLE IF NOT EXISTS realm_org_audit (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, anchor text NOT NULL, org text NOT NULL,
    actor text NOT NULL, action text NOT NULL, subject text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (anchor, org) REFERENCES realm_organizations(anchor, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS realm_org_audit_recent ON realm_org_audit(anchor, org, id DESC);
CREATE TABLE IF NOT EXISTS realm_webhooks (
    anchor text NOT NULL, id text NOT NULL, project text NOT NULL,
    url text NOT NULL, start_height bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(), revoked_at timestamptz,
    PRIMARY KEY (anchor, id)
);
CREATE INDEX IF NOT EXISTS realm_webhooks_project ON realm_webhooks(anchor, project);
CREATE TABLE IF NOT EXISTS realm_webhook_deliveries (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    anchor text NOT NULL, hook text NOT NULL, height bigint NOT NULL, tx integer NOT NULL, ordinal integer NOT NULL,
    kind text NOT NULL, body bytea NOT NULL, attempts integer NOT NULL DEFAULT 0, http_status integer,
    status text NOT NULL DEFAULT 'pending', available_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (anchor, hook, height, tx, ordinal),
    FOREIGN KEY (anchor, hook) REFERENCES realm_webhooks(anchor, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS realm_webhook_ready ON realm_webhook_deliveries(anchor, available_at, id) WHERE status='pending';
CREATE TABLE IF NOT EXISTS realm_event_bounties (
    anchor text NOT NULL, bounty text NOT NULL, project text NOT NULL,
    PRIMARY KEY (anchor, bounty)
);
CREATE INDEX IF NOT EXISTS realm_event_bounty_funding ON realm_events(anchor, (attributes->>'bounty')) WHERE kind='BountyFunded';
CREATE TABLE IF NOT EXISTS realm_github_projects (
    anchor text NOT NULL, project text NOT NULL, repository text NOT NULL, directory text NOT NULL, target text NOT NULL,
    claim_hash text NOT NULL, claim_expires_at timestamptz NOT NULL,
    installation bigint, repository_id bigint,
    PRIMARY KEY (anchor, project),
    UNIQUE (anchor, repository_id)
);
CREATE TABLE IF NOT EXISTS realm_github_jobs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    anchor text NOT NULL, project text NOT NULL, repository_id bigint NOT NULL,
    installation bigint NOT NULL, sha text NOT NULL, delivery text NOT NULL,
    status text NOT NULL DEFAULT 'pending', attempts integer NOT NULL DEFAULT 0,
    available_at timestamptz NOT NULL DEFAULT now(), detail text NOT NULL DEFAULT '',
    UNIQUE (anchor, delivery, project),
    UNIQUE (anchor, project, repository_id, sha)
);
CREATE INDEX IF NOT EXISTS realm_github_ready ON realm_github_jobs(anchor, available_at, id) WHERE status='pending';
CREATE INDEX IF NOT EXISTS realm_github_recent ON realm_github_jobs(anchor, project, id DESC);
