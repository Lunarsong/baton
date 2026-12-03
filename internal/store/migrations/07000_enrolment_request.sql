-- The slice 2b follow-up (follow-up plan, section 3; rulings 1 to 4, R53
-- and R54): enrolment requests, a host asking to be let in as a new
-- connection, for a human to approve on the web (RFC 8628). Times are UTC
-- milliseconds; JSON columns hold canonical JSON as TEXT; optional values
-- are NULL. A request is one row and one inert credential of kind
-- enrolment_request (bt_r_), whose connection_id is filled at approval; no
-- CHECK constrains a credential's kind. Nothing is rewritten and no event
-- is written (I1).

-- +goose Up

-- An enrolment request, at the instance level. user_code is the 8 letters
-- a human types, stored upper-case without the hyphen; credential_id is
-- the request code's credential. install_id, host_label and
-- client_version are the device's claims; client_address is where the
-- request came from, as the server saw it. requested is the request's
-- JSON (agent, new_agent, workspaces with roles, scopes, address_binding,
-- note); granted is what the approval gave (workspaces, roles, scopes,
-- binding, expiry, responsible). state is pending, approved or denied:
-- expiry is derived on read from expires_at, since nothing was granted and
-- nothing is swept. connection_id is the connection the approval added;
-- decided_by and decided_at who approved or denied it and when;
-- deny_reason why it was denied.
CREATE TABLE enrolment_request (
    id             TEXT   NOT NULL PRIMARY KEY,
    user_code      TEXT   NOT NULL,
    credential_id  TEXT   NOT NULL REFERENCES credential (id),
    install_id     TEXT   NOT NULL,
    host_label     TEXT   NOT NULL,
    client_address TEXT   NOT NULL DEFAULT '',
    client_version TEXT   NOT NULL DEFAULT '',
    requested      TEXT   NOT NULL,
    granted        TEXT,
    state          TEXT   NOT NULL,
    expires_at     BIGINT NOT NULL,
    connection_id  TEXT   REFERENCES connection (id),
    decided_by     TEXT,
    decided_at     BIGINT,
    deny_reason    TEXT,
    version        BIGINT NOT NULL DEFAULT 1,
    created_at     BIGINT NOT NULL,
    created_by     TEXT   NOT NULL,
    updated_at     BIGINT NOT NULL,
    updated_by     TEXT   NOT NULL
);
-- A user code names one pending request; a code of an expired pending
-- request stays reserved, so a new request draws another.
CREATE UNIQUE INDEX enrolment_request_user_code ON enrolment_request (user_code) WHERE state = 'pending';
CREATE INDEX enrolment_request_state ON enrolment_request (state, expires_at);

-- +goose Down
DROP INDEX enrolment_request_state;
DROP INDEX enrolment_request_user_code;
DROP TABLE enrolment_request;
