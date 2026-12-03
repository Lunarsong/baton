-- Arcs (arcs plan, section 3; ruling 4): each workspace's focus, a
-- document of its own versioned apart from config. One row per workspace
-- holds the current version's body as JSON (the release, Now, the
-- loose-work row's place, Next and Paused), with the proposal its last
-- change approved; updated_at and updated_by are its last change's, and
-- focus.changed holds every version's changes. No data, no event (I1).

-- +goose Up
CREATE TABLE focus (
    workspace_id BIGINT NOT NULL PRIMARY KEY,
    body         TEXT   NOT NULL DEFAULT '{}',
    proposal     TEXT   NOT NULL DEFAULT '',
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL
);

-- +goose Down
DROP TABLE focus;
