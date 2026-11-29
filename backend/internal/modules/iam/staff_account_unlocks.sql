SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
-- One row per owner-confirmed account unlock (#855): who unlocked whom, for
-- which Staff record, why and when. The reason is kept only here, never in
-- audit_events detail or logs. Append-only: an unlock already happened natively.
CREATE TABLE iam_staff_account_unlocks (
 tenant_id uuid NOT NULL,
 command_id uuid NOT NULL CHECK(command_id::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$'),
 actor_subject text NOT NULL CHECK(actor_subject ~ '^[A-Za-z0-9_-]{1,200}$'),
 target_subject text NOT NULL CHECK(target_subject ~ '^[A-Za-z0-9_-]{1,200}$' AND target_subject<>actor_subject),
 employer_kind text NOT NULL CHECK(employer_kind IN('hospital','pharmacy','supplier')),
 employer_id uuid NOT NULL CHECK(employer_id<>'00000000-0000-0000-0000-000000000000'),
 staff_id uuid NOT NULL CHECK(staff_id<>'00000000-0000-0000-0000-000000000000'),
 reason text NOT NULL CHECK(char_length(reason) BETWEEN 1 AND 500 AND reason=btrim(reason)),
 unlocked_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,command_id)
);
ALTER TABLE iam_staff_account_unlocks ENABLE ROW LEVEL SECURITY;
ALTER TABLE iam_staff_account_unlocks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON iam_staff_account_unlocks
 USING(hms_tenant_visible(tenant_id) AND tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid)
 WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
CREATE FUNCTION iam_staff_account_unlock_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 -- Authority is checked before the owner call; the record of a native unlock
 -- that already happened must not depend on the actor keeping that role.
 IF NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.actor_subject',true),'') THEN
  RAISE EXCEPTION 'attributed actor required' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER iam_staff_account_unlock_guard BEFORE INSERT ON iam_staff_account_unlocks FOR EACH ROW EXECUTE FUNCTION iam_staff_account_unlock_guard();
CREATE TRIGGER iam_staff_account_unlock_no_change BEFORE UPDATE OR DELETE ON iam_staff_account_unlocks FOR EACH ROW EXECUTE FUNCTION iam_membership_preserve();
CREATE TRIGGER iam_staff_account_unlock_no_truncate BEFORE TRUNCATE ON iam_staff_account_unlocks FOR EACH STATEMENT EXECUTE FUNCTION iam_membership_preserve();
CREATE POLICY assignment_target_purpose ON iam_staff_account_unlocks AS RESTRICTIVE FOR ALL USING(NULLIF(current_setting('app.iam_staff_selection',true),'') IS NULL) WITH CHECK(NULLIF(current_setting('app.iam_staff_selection',true),'') IS NULL);
CREATE POLICY assignment_target_delete ON iam_staff_account_unlocks AS RESTRICTIVE FOR DELETE USING(NULLIF(current_setting('app.iam_staff_selection',true),'') IS NULL);
SELECT iam_staff_selection_capture_integrity();
