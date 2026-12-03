-- Check reads the refused pickups of the enrolment requests a person
-- approved: each request's credential's security_event rows since Check's
-- window. This index bounds that read to those rows. No data, no event
-- (I1).

-- +goose Up
CREATE INDEX security_event_credential ON security_event (credential_id, last_at);

-- +goose Down
DROP INDEX security_event_credential;
