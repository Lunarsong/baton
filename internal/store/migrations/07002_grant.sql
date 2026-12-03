-- The slice 2b follow-up (follow-up plan, section 3; ruling 10):
-- provisioning grants, an admin's bounded right, given ahead of time, for
-- a named agent to add connections and agent members. The plan's table is
-- named provisioning_grant, since GRANT is a reserved word in PostgreSQL.
-- Nothing is rewritten and no event is written (I1).

-- +goose Up

-- A grant, at the instance level. grantee is the agent that may use it;
-- granted_by the admin who gave it, responsible for what it makes. The
-- ceiling: workspaces (ids), scopes, roles and agents (the agent ids it
-- may add connections for, besides itself and the agents it made) as JSON
-- lists; new_agents (0 or 1) whether it may create agents; binding the
-- loosest address binding (subnet or exact); max_count the uses in all.
-- used_count counts the uses, never above max_count. Expiry is derived on
-- read from expires_at; revoked_at, revoked_by and revoke_reason say who
-- revoked it, when and why.
CREATE TABLE provisioning_grant (
    id            TEXT   NOT NULL PRIMARY KEY,
    grantee       TEXT   NOT NULL REFERENCES actor (id),
    granted_by    TEXT   NOT NULL REFERENCES actor (id),
    workspaces    TEXT   NOT NULL DEFAULT '[]',
    scopes        TEXT   NOT NULL DEFAULT '[]',
    roles         TEXT   NOT NULL DEFAULT '[]',
    agents        TEXT   NOT NULL DEFAULT '[]',
    new_agents    BIGINT NOT NULL DEFAULT 0,
    binding       TEXT   NOT NULL DEFAULT 'subnet',
    max_count     BIGINT NOT NULL,
    used_count    BIGINT NOT NULL DEFAULT 0,
    expires_at    BIGINT NOT NULL,
    revoked_at    BIGINT,
    revoked_by    TEXT,
    revoke_reason TEXT,
    version       BIGINT NOT NULL DEFAULT 1,
    created_at    BIGINT NOT NULL,
    created_by    TEXT   NOT NULL,
    updated_at    BIGINT NOT NULL,
    updated_by    TEXT   NOT NULL
);
CREATE INDEX provisioning_grant_grantee ON provisioning_grant (grantee) WHERE revoked_at IS NULL;

-- +goose Down
DROP INDEX provisioning_grant_grantee;
DROP TABLE provisioning_grant;
