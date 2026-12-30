-- A workspace grant (BAT-4, BAT-D134 A): a person who runs the server lets
-- one agent, over one connection, make up to max_count workspaces before
-- expires_at. giver is that person, the admin of each workspace made.
-- key_prefix is what each key starts with, empty for any. join_roles, a
-- JSON list, is what the agent joins each one as, NULL when it joins none,
-- and join_scopes what the connection held then, and must still hold.
-- used_count counts the workspaces made, never above max_count. Expiry is
-- derived on read. ended_at and end_reason say when and why it ended for
-- good, and ended_by the person who ended it, or whose act on the giver,
-- the agent or the connection did.
-- A table of its own: a provisioning grant is held by an agent, in
-- workspaces it names, under a ceiling this one has none of.
-- No row is rewritten and no event is written (I1).

-- +goose Up
CREATE TABLE workspace_grant (
    id            TEXT   NOT NULL PRIMARY KEY,
    agent_id      TEXT   NOT NULL REFERENCES actor (id),
    connection_id TEXT   NOT NULL REFERENCES connection (id),
    giver         TEXT   NOT NULL REFERENCES actor (id),
    max_count     BIGINT NOT NULL,
    used_count    BIGINT NOT NULL DEFAULT 0,
    key_prefix    TEXT   NOT NULL DEFAULT '',
    join_roles    TEXT,
    join_scopes   TEXT   NOT NULL DEFAULT '[]',
    expires_at    BIGINT NOT NULL,
    ended_at      BIGINT,
    ended_by      TEXT,
    end_reason    TEXT,
    version       BIGINT NOT NULL DEFAULT 1,
    created_at    BIGINT NOT NULL,
    created_by    TEXT   NOT NULL,
    updated_at    BIGINT NOT NULL,
    updated_by    TEXT   NOT NULL
);
CREATE INDEX workspace_grant_connection ON workspace_grant (connection_id) WHERE ended_at IS NULL;
CREATE INDEX workspace_grant_giver ON workspace_grant (giver);

-- +goose Down
DROP INDEX workspace_grant_giver;
DROP INDEX workspace_grant_connection;
DROP TABLE workspace_grant;
