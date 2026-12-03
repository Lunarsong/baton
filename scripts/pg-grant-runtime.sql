-- Grants Baton's runtime role on PostgreSQL (appendix G6; slice 4 plan,
-- section 4): the role baton serve connects as (--database-url) may read
-- and write every table but event, which it may only read and append to;
-- it redacts an event only through the owner's SECURITY DEFINER function
-- baton_redact_event, which accepts the marker's shape alone.
--
-- Run it as the owner role, which ran `baton migrate`, after each upgrade:
--
--   psql "$OWNER_DATABASE_URL" -v runtime=baton_app -f scripts/pg-grant-runtime.sql
--
-- It creates the role, without a password and unable to sign in, when it
-- does not exist; give it one and let it sign in yourself:
--
--   ALTER ROLE baton_app LOGIN PASSWORD '…';
--
-- Tables and sequences a later migration creates get the same grants by
-- default. It changes nothing else, and running it again changes nothing.

\set ON_ERROR_STOP on

SELECT format('CREATE ROLE %I NOLOGIN', :'runtime')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'runtime') \gexec

-- The runtime role must not own event, or it could drop the triggers.
SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'public' AND tablename = 'event' AND tableowner = :'runtime') AS owns_event \gset
\if :owns_event
DO $$ BEGIN RAISE EXCEPTION 'the runtime role owns event; run this script as the owner role, which owns Baton''s tables'; END $$;
\endif

SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), :'runtime') \gexec
SELECT format('GRANT USAGE ON SCHEMA public TO %I', :'runtime') \gexec
SELECT format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %I', :'runtime') \gexec
SELECT format('GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO %I', :'runtime') \gexec
SELECT format('REVOKE UPDATE, DELETE, TRUNCATE ON event FROM %I', :'runtime') \gexec
SELECT format('REVOKE TRUNCATE ON ALL TABLES IN SCHEMA public FROM %I', :'runtime') \gexec

-- A function's EXECUTE is everyone's by default: the redaction function is
-- the runtime role's alone.
REVOKE EXECUTE ON FUNCTION baton_redact_event(BIGINT, BIGINT, TEXT) FROM PUBLIC;
SELECT format('GRANT EXECUTE ON FUNCTION baton_redact_event(BIGINT, BIGINT, TEXT) TO %I', :'runtime') \gexec

-- What later migrations create, as the owner role.
SELECT format('ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %I', :'runtime') \gexec
SELECT format('ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO %I', :'runtime') \gexec

\echo runtime role :runtime granted
