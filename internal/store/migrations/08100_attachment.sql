-- Slice 4 (slice 4 plan, section 3; appendix D5, E2, G9): attachments, the
-- files they keep, and the references to them.
--
-- blob is a file's bytes in a workspace, once per SHA-256 (I18): its size
-- and sniffed type, its key in the store (<workspace id>/<sha256>), its
-- thumbnails' key and state (pending, ready or no_preview), and when a
-- redaction removed it. attachment is one upload on a ticket, optionally
-- on one of its entries: its base filename and metadata (meta, a JSON
-- object of at most 20 pairs), its kind (image, text, archive or other),
-- whether the lint read it whole and under which workspace ruleset, what an
-- archive's lint read inside it, a text file's lines and a picture's
-- pixels and frames, and when a redaction or its uploader's withdrawal
-- ended it (redacted_*, withdrawn_*); created_by is the uploader (I4).
--
-- attachment_ref is derived state, outside the hash: one row per place
-- that cites an attachment (summary, entry, decision, decision_answer or
-- item; body, options[1].images[2], looks[0], images[0] or evidence[3]),
-- written by the command that stores the reference. attachment_ref_start
-- records, per workspace, its event head when this migration ran: text an
-- event at or below it wrote holds no references (ruling 34). blob_job is
-- bookkeeping for the jobs that make thumbnails and delete bytes.
-- workspace.stored_bytes is the size of its live blobs, each hash once,
-- which its quota counts (ruling 35).
--
-- It inserts rows only into attachment_ref_start, which it creates, and
-- writes no event (I1).

-- +goose Up
CREATE TABLE blob (
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    sha256       TEXT   NOT NULL,
    size         BIGINT NOT NULL,
    media_type   TEXT   NOT NULL,
    storage_key  TEXT   NOT NULL,
    thumb_key    TEXT,
    thumb_state  TEXT   NOT NULL,
    redacted_at  BIGINT,
    redacted_seq BIGINT,
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, sha256)
);

CREATE TABLE attachment (
    id                   TEXT   NOT NULL PRIMARY KEY,
    workspace_id         BIGINT NOT NULL,
    ticket_id            TEXT   NOT NULL,
    entry_id             TEXT,
    blob_sha256          TEXT   NOT NULL,
    filename             TEXT   NOT NULL,
    media_type           TEXT   NOT NULL,
    kind                 TEXT   NOT NULL,
    size                 BIGINT NOT NULL,
    meta                 TEXT   NOT NULL DEFAULT '{}',
    linted               BIGINT NOT NULL DEFAULT 0,
    lint_ruleset_version BIGINT NOT NULL DEFAULT 0,
    linted_inside        TEXT,
    lines                BIGINT,
    width                BIGINT,
    height               BIGINT,
    frames               BIGINT,
    created_seq          BIGINT NOT NULL,
    redacted_seq         BIGINT,
    redacted_at          BIGINT,
    redacted_by          TEXT,
    withdrawn_seq        BIGINT,
    withdrawn_at         BIGINT,
    withdrawn_by         TEXT,
    version              BIGINT NOT NULL DEFAULT 1,
    created_at           BIGINT NOT NULL,
    created_by           TEXT   NOT NULL,
    updated_at           BIGINT NOT NULL,
    updated_by           TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id),
    FOREIGN KEY (workspace_id, entry_id) REFERENCES entry (workspace_id, id),
    FOREIGN KEY (workspace_id, blob_sha256) REFERENCES blob (workspace_id, sha256)
);
CREATE INDEX attachment_ticket ON attachment (workspace_id, ticket_id, created_seq);
CREATE INDEX attachment_blob ON attachment (workspace_id, blob_sha256);

CREATE TABLE attachment_ref (
    workspace_id  BIGINT NOT NULL,
    attachment_id TEXT   NOT NULL,
    object        TEXT   NOT NULL,
    object_id     TEXT   NOT NULL,
    place         TEXT   NOT NULL,
    seq           BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, object, object_id, place, attachment_id),
    FOREIGN KEY (workspace_id, attachment_id) REFERENCES attachment (workspace_id, id)
);
CREATE INDEX attachment_ref_attachment ON attachment_ref (workspace_id, attachment_id);

CREATE TABLE attachment_ref_start (
    workspace_id BIGINT NOT NULL PRIMARY KEY,
    seq          BIGINT NOT NULL
);
INSERT INTO attachment_ref_start (workspace_id, seq)
SELECT w.id, COALESCE((SELECT MAX(e.seq) FROM event e WHERE e.workspace_id = w.id), 0) FROM workspace w;

CREATE TABLE blob_job (
    workspace_id BIGINT NOT NULL,
    kind         TEXT   NOT NULL,
    key          TEXT   NOT NULL,
    state        TEXT   NOT NULL,
    attempts     BIGINT NOT NULL DEFAULT 0,
    next_at      BIGINT NOT NULL,
    last_error   TEXT,
    created_at   BIGINT NOT NULL,
    updated_at   BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, kind, key)
);
CREATE INDEX blob_job_due ON blob_job (state, next_at);

ALTER TABLE workspace ADD COLUMN stored_bytes BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE workspace DROP COLUMN stored_bytes;
DROP TABLE blob_job;
DROP TABLE attachment_ref_start;
DROP TABLE attachment_ref;
DROP TABLE attachment;
DROP TABLE blob;
