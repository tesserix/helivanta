SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
-- An administrator unlock (#855) is retained as an intent before the identity
-- owner is called, in the same transaction as its authorization and
-- staff_account_unlock_requested audit, so an unlock that happens natively
-- after a lost answer can always be reconciled and attributed. The reason is
-- kept only here, never in audit_events or logs.
CREATE TABLE iam_staff_account_unlocks (
 tenant_id uuid NOT NULL,
 command_id uuid NOT NULL CHECK(command_id::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$'),
 actor_subject text NOT NULL CHECK(actor_subject ~ '^[A-Za-z0-9_-]{1,200}$'),
 target_subject text NOT NULL CHECK(target_subject ~ '^[A-Za-z0-9_-]{1,200}$' AND target_subject<>actor_subject),
 employer_kind text NOT NULL CHECK(employer_kind IN('hospital','pharmacy','supplier')),
 employer_id uuid NOT NULL CHECK(employer_id<>'00000000-0000-0000-0000-000000000000'),
 staff_id uuid NOT NULL CHECK(staff_id<>'00000000-0000-0000-0000-000000000000'),
 staff_version bigint NOT NULL CHECK(staff_version BETWEEN 1 AND 9007199254740991),
 reason text NOT NULL CHECK(char_length(reason) BETWEEN 1 AND 500 AND reason=btrim(reason)),
 requested_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,command_id)
);
-- The final answer for an intent. No row means unsettled: the owner may or
-- may not have unlocked. completed, not_locked and rejected are the owner's
-- stored receipt; abandoned means the owner never claimed the command, so it
-- did nothing natively; unconfirmed means it was not settled within seven
-- days or the owner refused the read, and needs support.
CREATE TABLE iam_staff_account_unlock_outcomes (
 tenant_id uuid NOT NULL,
 command_id uuid NOT NULL,
 result text NOT NULL CHECK(result IN('completed','not_locked','rejected','abandoned','unconfirmed')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,command_id),
 FOREIGN KEY(tenant_id,command_id) REFERENCES iam_staff_account_unlocks(tenant_id,command_id)
);
-- The reconciler's schedule, the only mutable unlock row. Exponential backoff
-- keeps an owner that cannot answer some commands from starving the rest.
CREATE TABLE iam_staff_account_unlock_attempts (
 tenant_id uuid NOT NULL,
 command_id uuid NOT NULL,
 attempts integer NOT NULL DEFAULT 0 CHECK(attempts>=0),
 next_attempt_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,command_id),
 FOREIGN KEY(tenant_id,command_id) REFERENCES iam_staff_account_unlocks(tenant_id,command_id)
);
CREATE INDEX iam_staff_account_unlock_attempts_due ON iam_staff_account_unlock_attempts(next_attempt_at);
CREATE FUNCTION iam_staff_account_unlock_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 -- Authority is checked in Go inside the same transaction; this pins attribution.
 IF NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.actor_subject',true),'') THEN
  RAISE EXCEPTION 'attributed actor required' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER iam_staff_account_unlock_guard BEFORE INSERT ON iam_staff_account_unlocks FOR EACH ROW EXECUTE FUNCTION iam_staff_account_unlock_guard();
CREATE TRIGGER iam_staff_account_unlocks_no_change BEFORE UPDATE OR DELETE ON iam_staff_account_unlocks FOR EACH ROW EXECUTE FUNCTION iam_membership_preserve();
CREATE TRIGGER iam_staff_account_unlock_outcomes_no_change BEFORE UPDATE OR DELETE ON iam_staff_account_unlock_outcomes FOR EACH ROW EXECUTE FUNCTION iam_membership_preserve();
CREATE TRIGGER iam_staff_account_unlock_attempts_no_delete BEFORE DELETE ON iam_staff_account_unlock_attempts FOR EACH ROW EXECUTE FUNCTION iam_membership_preserve();
DO $tables$
DECLARE relation text;
BEGIN
 FOREACH relation IN ARRAY ARRAY['iam_staff_account_unlocks','iam_staff_account_unlock_outcomes','iam_staff_account_unlock_attempts'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',relation);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',relation);
  EXECUTE format('CREATE POLICY tenant_isolation ON %I USING(hms_tenant_visible(tenant_id) AND tenant_id=NULLIF(current_setting(''app.tenant_id'',true),'''')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting(''app.tenant_id'',true),'''')::uuid)',relation);
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION iam_membership_preserve()',relation||'_no_truncate',relation);
  EXECUTE format('CREATE POLICY assignment_target_purpose ON %I AS RESTRICTIVE FOR ALL USING(NULLIF(current_setting(''app.iam_staff_selection'',true),'''') IS NULL) WITH CHECK(NULLIF(current_setting(''app.iam_staff_selection'',true),'''') IS NULL)',relation);
  EXECUTE format('CREATE POLICY assignment_target_delete ON %I AS RESTRICTIVE FOR DELETE USING(NULLIF(current_setting(''app.iam_staff_selection'',true),'''') IS NULL)',relation);
 END LOOP;
END $tables$;
-- The reconciler finds due intents across tenants through the system pool;
-- it reads only these columns, then settles each under WithTenant.
GRANT SELECT (tenant_id, command_id) ON iam_staff_account_unlock_outcomes TO helivanta_system;
GRANT SELECT (tenant_id, command_id, next_attempt_at) ON iam_staff_account_unlock_attempts TO helivanta_system;
SELECT iam_staff_selection_capture_integrity();
