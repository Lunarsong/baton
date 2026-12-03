-- Slice 4 (slice 4 plan, section 3; appendix E7; rulings 11, 12 and 29):
-- versioned templates.
--
-- template is a workspace's pointer to a template's versions: its key, what
-- it makes (ticket, entry or decision), its state (active or retired) and
-- its active version, 0 for a seed's. Baton's seeds are built in as
-- version 0 and have no row until a version is written. template_version
-- is insert-only (E7; 08104's triggers): its number, the type it makes, its
-- fields and sections (JSON lists), the hash of both, the proposal it came
-- from, and the event that wrote it. ticket.template_version_id records the
-- version a ticket was created from. No data, no event (I1).

-- +goose Up
CREATE TABLE template (
    id             TEXT   NOT NULL PRIMARY KEY,
    workspace_id   BIGINT NOT NULL REFERENCES workspace (id),
    key            TEXT   NOT NULL,
    target_kind    TEXT   NOT NULL,
    state          TEXT   NOT NULL,
    active_version BIGINT NOT NULL DEFAULT 0,
    retire_reason  TEXT,
    version        BIGINT NOT NULL DEFAULT 1,
    created_at     BIGINT NOT NULL,
    created_by     TEXT   NOT NULL,
    updated_at     BIGINT NOT NULL,
    updated_by     TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, key)
);

CREATE TABLE template_version (
    id           TEXT   NOT NULL PRIMARY KEY,
    workspace_id BIGINT NOT NULL,
    template_id  TEXT   NOT NULL,
    key          TEXT   NOT NULL,
    number       BIGINT NOT NULL,
    target_kind  TEXT   NOT NULL,
    target       TEXT,
    fields       TEXT   NOT NULL DEFAULT '[]',
    sections     TEXT   NOT NULL DEFAULT '[]',
    body_hash    TEXT   NOT NULL,
    proposal_id  TEXT,
    created_seq  BIGINT NOT NULL,
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, key, number),
    FOREIGN KEY (workspace_id, template_id) REFERENCES template (workspace_id, id)
);

ALTER TABLE ticket ADD COLUMN template_version_id TEXT;

-- +goose Down
ALTER TABLE ticket DROP COLUMN template_version_id;
DROP TABLE template_version;
DROP TABLE template;
