-- Slice 3 (slice 3 plan, section 3; ruling 16): the last sequence number a
-- session's notices delivered, per workspace, beside the digest's seq on
-- 2d's touch table and flushed with it by seen. A lost flush repeats a
-- notice, never drops one. No data, no event (I1).

-- +goose Up
ALTER TABLE session_seq ADD COLUMN notice_seq BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE session_seq DROP COLUMN notice_seq;
