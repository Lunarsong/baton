-- Slice 4 (slice 4 plan, section 3; appendix D1 to D4; rulings 6 and 7): a
-- workspace's own lint rules and allow-list, and its rulesets.
--
-- lint_rule is one rule a workspace adds to Baton's defaults: its id as
-- refusals name it (rule), a literal or an RE2 pattern (kind), the pattern
-- and its SHA-256, whether it is confidential (its pattern and matches
-- never reach a token), why, and its state (active or removed, never
-- deleted). lint_allow is one pattern a rule lets pass, never token-baton,
-- with the proposal it came from when an agent proposed it. lint_ruleset
-- records each version of a workspace's rules: the version of Baton's
-- defaults it applies and the hash of the workspace's own rules and allow
-- entries, empty while it has none. workspace.lint_version is the version
-- in force, which each event records as its lint_ruleset_version.
--
-- Each workspace gets rulesets 1 and 2, version 2 adding Baton's
-- known-key-prefix rule (ruling 7), and version 2 is in force. It inserts
-- rows only into lint_ruleset, which it creates, and writes no event (I1).

-- +goose Up
CREATE TABLE lint_rule (
    id           TEXT   NOT NULL PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    rule         TEXT   NOT NULL,
    kind         TEXT   NOT NULL,
    pattern      TEXT   NOT NULL,
    pattern_hash TEXT   NOT NULL,
    confidential BIGINT NOT NULL DEFAULT 0,
    reason       TEXT   NOT NULL,
    state        TEXT   NOT NULL,
    removed_seq  BIGINT,
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    UNIQUE (workspace_id, id)
);
CREATE INDEX lint_rule_state ON lint_rule (workspace_id, state);
CREATE UNIQUE INDEX lint_rule_active ON lint_rule (workspace_id, rule) WHERE state = 'active';

CREATE TABLE lint_allow (
    id           TEXT   NOT NULL PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    rule         TEXT   NOT NULL,
    kind         TEXT   NOT NULL,
    pattern      TEXT   NOT NULL,
    pattern_hash TEXT   NOT NULL,
    reason       TEXT   NOT NULL,
    state        TEXT   NOT NULL,
    proposal_id  TEXT,
    removed_seq  BIGINT,
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    UNIQUE (workspace_id, id)
);
CREATE INDEX lint_allow_state ON lint_allow (workspace_id, state);

CREATE TABLE lint_ruleset (
    workspace_id     BIGINT NOT NULL REFERENCES workspace (id),
    version          BIGINT NOT NULL,
    defaults_version BIGINT NOT NULL,
    rules_hash       TEXT   NOT NULL DEFAULT '',
    created_seq      BIGINT NOT NULL,
    created_at       BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, version)
);
INSERT INTO lint_ruleset (workspace_id, version, defaults_version, rules_hash, created_seq, created_at)
SELECT id, 1, 1, '', 0, created_at FROM workspace;
INSERT INTO lint_ruleset (workspace_id, version, defaults_version, rules_hash, created_seq, created_at)
SELECT id, 2, 2, '', 0, created_at FROM workspace;

ALTER TABLE workspace ADD COLUMN lint_version BIGINT NOT NULL DEFAULT 2;

-- +goose Down
ALTER TABLE workspace DROP COLUMN lint_version;
DROP TABLE lint_ruleset;
DROP TABLE lint_allow;
DROP TABLE lint_rule;
