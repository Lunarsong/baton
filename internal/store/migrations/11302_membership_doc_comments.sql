-- Design documents (design-docs plan, section 3; BAT-D47): where a person
-- reads a document's comments, '' (beside each section) or under (under
-- it, folded), set through doc.prefs. No data, no event (I1).

-- +goose Up
ALTER TABLE membership ADD COLUMN doc_comments TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE membership DROP COLUMN doc_comments;
