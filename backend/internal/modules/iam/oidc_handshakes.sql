SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
-- #915 spec D2. The sealed helivanta_oidc cookie is single-use: the callback
-- records the hash of its state here before exchanging the code, and a
-- second callback with the same cookie finds the row and is refused. The
-- seal alone cannot tell a replay from a first use. Sign-in has not chosen
-- a tenant, so this follows login_attempt's non-tenant, no-RLS rule
-- (0004_iam) and is on tenantdb's lintAllowlist. Rows are needed only until
-- the seal itself expires and are swept with login_attempt.
CREATE TABLE iam_oidc_handshakes (
  state_hash text        PRIMARY KEY CHECK (state_hash ~ '^[0-9a-f]{64}$'),
  expires_at timestamptz NOT NULL
);
CREATE INDEX iam_oidc_handshakes_expires_at_idx ON iam_oidc_handshakes (expires_at);
