-- Interactive pages (R400): an attachment of the kind page is a zip with
-- index.html at its root. title is its index.html's <title>, at most 200
-- characters, and files its file count; both stay NULL on every other
-- kind. A redaction of the attachment's content or of its title clears or
-- marks title as it does linted_inside. No data, no event (I1).

-- +goose Up
ALTER TABLE attachment ADD COLUMN title TEXT;
ALTER TABLE attachment ADD COLUMN files BIGINT;

-- +goose Down
ALTER TABLE attachment DROP COLUMN files;
ALTER TABLE attachment DROP COLUMN title;
