-- R406 part 4 (BAT-184): a decision or an approval shared, to decide (or
-- approve) or to weigh in, and the leanings of those asked to weigh in.
--
-- shared_with is one share: its subject (decision, or approval), the
-- subject's id (a decision's id, or the approval wait's), the party shared
-- with (a member's handle, which never changes, or role:<label>), the
-- level (decide, approve or weigh_in), who shared it (an actor id; for a
-- kind's weighs_in, the raiser, with by_kind 1), confirm (1 when the sharer
-- ratifies the answer) and its event. A party is shared with once per
-- subject; a weigh-in raised to decide changes its level.
--
-- leaning is one person's leaning on a subject, replaced until the subject
-- is answered: the option (a decision's option key, or approve or
-- send_back), a line of at most 200 characters on why, and the event that
-- last set it.

-- +goose Up
CREATE TABLE shared_with (
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    subject      TEXT   NOT NULL,
    subject_id   TEXT   NOT NULL,
    party        TEXT   NOT NULL,
    level        TEXT   NOT NULL,
    shared_by    TEXT   NOT NULL,
    by_kind      BIGINT NOT NULL DEFAULT 0,
    confirm      BIGINT NOT NULL DEFAULT 0,
    created_at   BIGINT NOT NULL,
    created_seq  BIGINT NOT NULL,
    version      BIGINT NOT NULL DEFAULT 1,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, subject, subject_id, party)
);

CREATE TABLE leaning (
    id           TEXT   NOT NULL PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    subject      TEXT   NOT NULL,
    subject_id   TEXT   NOT NULL,
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    option_key   TEXT   NOT NULL,
    line         TEXT   NOT NULL DEFAULT '',
    seq          BIGINT NOT NULL,
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    UNIQUE (workspace_id, subject, subject_id, actor_id)
);

-- +goose Down
DROP TABLE leaning;
DROP TABLE shared_with;
