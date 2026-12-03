-- Slice 4 (slice 4 plan, sections 2 and 3; ruling 22): an answer's
-- pictures, beside its comment, which stays plain text: a JSON list of
-- {image, caption, alt}, empty for every answer before it. Adding a column
-- with a constant default fires no update trigger on either engine, so
-- 06003's insert-only trigger is untouched. No data, no event (I1).

-- +goose Up
ALTER TABLE decision_answer ADD COLUMN images TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE decision_answer DROP COLUMN images;
