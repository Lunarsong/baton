-- Identity (plan section 3's range 01000 to 01999): one live connection per
-- (agent, install id). A revoked connection keeps its install id as
-- history, and the same configuration directory may enrol again for a new
-- connection of the same agent, as revocation and re-enrolment need.

-- +goose Up
DROP INDEX connection_install;
CREATE UNIQUE INDEX connection_install ON connection (agent_id, install_id) WHERE revoked_at IS NULL;

-- +goose Down
DROP INDEX connection_install;
CREATE UNIQUE INDEX connection_install ON connection (agent_id, install_id);
