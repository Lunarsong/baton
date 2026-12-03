-- The slice 2b follow-up (follow-up plan, section 3): what made a
-- connection, a membership or an agent. grant_id names the provisioning
-- grant a use made it under (audit verify checks each has its
-- grant.used); request_id the enrolment request whose approval added the
-- connection. Both are NULL for every row made otherwise, so no row is
-- rewritten and no event is written (I1).

-- +goose Up
ALTER TABLE connection ADD COLUMN grant_id TEXT REFERENCES provisioning_grant (id);
ALTER TABLE connection ADD COLUMN request_id TEXT REFERENCES enrolment_request (id);
ALTER TABLE membership ADD COLUMN grant_id TEXT REFERENCES provisioning_grant (id);
ALTER TABLE actor ADD COLUMN grant_id TEXT REFERENCES provisioning_grant (id);
CREATE INDEX connection_grant ON connection (grant_id);
CREATE INDEX membership_grant ON membership (grant_id);
CREATE INDEX actor_grant ON actor (grant_id);

-- +goose Down
DROP INDEX actor_grant;
DROP INDEX membership_grant;
DROP INDEX connection_grant;
ALTER TABLE actor DROP COLUMN grant_id;
ALTER TABLE membership DROP COLUMN grant_id;
ALTER TABLE connection DROP COLUMN request_id;
ALTER TABLE connection DROP COLUMN grant_id;
