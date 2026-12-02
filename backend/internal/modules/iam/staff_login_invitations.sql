SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
-- A Workforce sign-in invitation (#1948). The row is retained, with its
-- authorization and staff_login_invitation_requested audit, before the
-- identity owner is called, so a lost Create or Deliver answer can always be
-- settled and attributed. The email and names are protected personal data:
-- they live only here, never in audit_events, history, outbox or logs.
CREATE TABLE iam_staff_login_invitations (
 tenant_id uuid NOT NULL,
 id uuid NOT NULL CHECK(id::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$'),
 employer_kind text NOT NULL CHECK(employer_kind IN('hospital','pharmacy','supplier')),
 employer_id uuid NOT NULL CHECK(employer_id<>'00000000-0000-0000-0000-000000000000'),
 staff_id uuid NOT NULL CHECK(staff_id<>'00000000-0000-0000-0000-000000000000'),
 staff_version bigint NOT NULL CHECK(staff_version BETWEEN 1 AND 9007199254740991),
 owner_command_id uuid NOT NULL CHECK(owner_command_id::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$'),
 account_subject text CHECK(account_subject ~ '^[A-Za-z0-9_-]{1,200}$'),
 email text NOT NULL CHECK(char_length(email) BETWEEN 3 AND 254 AND email=btrim(email)),
 given_name text NOT NULL CHECK(char_length(given_name) BETWEEN 1 AND 200 AND given_name=btrim(given_name)),
 family_name text NOT NULL CHECK(char_length(family_name) BETWEEN 1 AND 200 AND family_name=btrim(family_name)),
 inviter_subject text NOT NULL CHECK(inviter_subject ~ '^[A-Za-z0-9_-]{1,200}$' AND inviter_subject IS DISTINCT FROM account_subject),
 state text NOT NULL CHECK(state IN('sending','unresolved','account_created','sent','joined','needs_admin','expired','rejected','abandoned','unconfirmed')),
 version bigint NOT NULL CHECK(version>=1),
 delivery_id uuid NOT NULL CHECK(delivery_id::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$'),
 -- The delivery a resend replaced, restored when the owner refuses or limits
 -- the resend, so an unsent delivery is never retained as the current one.
 previous_delivery_id uuid,
 valid_until timestamptz,
 attempts integer NOT NULL DEFAULT 0 CHECK(attempts>=0),
 next_attempt_at timestamptz NOT NULL,
 settle_by timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id),
 UNIQUE(tenant_id,owner_command_id),
 CHECK(state NOT IN('account_created','sent','joined','needs_admin','expired') OR account_subject IS NOT NULL),
 CHECK(state NOT IN('sent','joined','needs_admin','expired') OR valid_until IS NOT NULL)
);
-- At most one open invitation per Staff record; one owner account is one
-- invitation. An expired invitation does not hold the record, so it can be
-- invited again; needs_admin does, until another administrator resolves it.
CREATE UNIQUE INDEX iam_staff_login_invitations_live_staff ON iam_staff_login_invitations(tenant_id,employer_kind,employer_id,staff_id) WHERE state IN('sending','unresolved','account_created','sent','needs_admin');
CREATE UNIQUE INDEX iam_staff_login_invitations_account ON iam_staff_login_invitations(tenant_id,account_subject) WHERE account_subject IS NOT NULL;
CREATE INDEX iam_staff_login_invitations_staff ON iam_staff_login_invitations(tenant_id,employer_kind,employer_id,staff_id,created_at DESC,id DESC);
CREATE INDEX iam_staff_login_invitations_inviter ON iam_staff_login_invitations(tenant_id,inviter_subject,created_at);
CREATE INDEX iam_staff_login_invitations_due ON iam_staff_login_invitations(next_attempt_at) WHERE state IN('sending','unresolved','account_created','sent');

-- One row per state the invitation has held, with who moved it and when.
CREATE TABLE iam_staff_login_invitation_history (
 tenant_id uuid NOT NULL,
 invitation_id uuid NOT NULL,
 version bigint NOT NULL CHECK(version>=1),
 state text NOT NULL,
 actor_subject text NOT NULL CHECK(actor_subject ~ '^[A-Za-z0-9_-]{1,200}$'),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,invitation_id,version),
 FOREIGN KEY(tenant_id,invitation_id) REFERENCES iam_staff_login_invitations(tenant_id,id)
);

CREATE FUNCTION iam_staff_login_invitation_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE actor text:=NULLIF(current_setting('app.actor_subject',true),'');
BEGIN
 -- Authority is checked in Go inside the same transaction; this pins
 -- attribution and the legal state machine.
 IF actor IS NULL THEN
  RAISE EXCEPTION 'attributed actor required' USING ERRCODE='23514';
 END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.inviter_subject IS DISTINCT FROM actor OR NEW.state<>'sending' OR NEW.version<>1 OR NEW.account_subject IS NOT NULL OR NEW.valid_until IS NOT NULL THEN
   RAISE EXCEPTION 'an invitation starts sending, attributed to its inviter' USING ERRCODE='23514';
  END IF;
  NEW.created_at:=clock_timestamp();
  NEW.updated_at:=NEW.created_at;
  RETURN NEW;
 END IF;
 IF (NEW.tenant_id,NEW.id,NEW.employer_kind,NEW.employer_id,NEW.staff_id,NEW.staff_version,NEW.owner_command_id,NEW.email,NEW.given_name,NEW.family_name,NEW.inviter_subject,NEW.created_at)
   IS DISTINCT FROM (OLD.tenant_id,OLD.id,OLD.employer_kind,OLD.employer_id,OLD.staff_id,OLD.staff_version,OLD.owner_command_id,OLD.email,OLD.given_name,OLD.family_name,OLD.inviter_subject,OLD.created_at)
   OR (OLD.account_subject IS NOT NULL AND NEW.account_subject IS DISTINCT FROM OLD.account_subject) THEN
  RAISE EXCEPTION 'an invitation keeps its target, contact and account' USING ERRCODE='23514';
 END IF;
 IF NEW.state<>OLD.state AND NOT (OLD.state,NEW.state) IN (
  ('sending','unresolved'),('sending','account_created'),('sending','sent'),('sending','rejected'),('sending','abandoned'),('sending','unconfirmed'),
  ('unresolved','account_created'),('unresolved','sent'),('unresolved','rejected'),('unresolved','abandoned'),('unresolved','unconfirmed'),
  ('account_created','sent'),('account_created','unresolved'),('account_created','unconfirmed'),
  ('sent','sending'),('sent','joined'),('sent','needs_admin'),('sent','expired'),
  ('expired','sending')) THEN
  RAISE EXCEPTION 'illegal invitation transition' USING ERRCODE='23514';
 END IF;
 IF OLD.state IN('joined','needs_admin','rejected','abandoned','unconfirmed') THEN
  RAISE EXCEPTION 'a settled invitation is final' USING ERRCODE='23514';
 END IF;
 -- The version guards what an administrator sees, not reconcile scheduling.
 IF (NEW.state,NEW.delivery_id,NEW.valid_until,NEW.account_subject) IS DISTINCT FROM (OLD.state,OLD.delivery_id,OLD.valid_until,OLD.account_subject) THEN
  NEW.version:=OLD.version+1;
  NEW.updated_at:=clock_timestamp();
 ELSE
  NEW.version:=OLD.version;
  NEW.updated_at:=OLD.updated_at;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER iam_staff_login_invitation_guard BEFORE INSERT OR UPDATE ON iam_staff_login_invitations FOR EACH ROW EXECUTE FUNCTION iam_staff_login_invitation_guard();

CREATE FUNCTION iam_staff_login_invitation_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' OR NEW.version<>OLD.version THEN
  INSERT INTO iam_staff_login_invitation_history(tenant_id,invitation_id,version,state,actor_subject)
  VALUES(NEW.tenant_id,NEW.id,NEW.version,NEW.state,current_setting('app.actor_subject'));
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER iam_staff_login_invitation_record AFTER INSERT OR UPDATE ON iam_staff_login_invitations FOR EACH ROW EXECUTE FUNCTION iam_staff_login_invitation_record();
CREATE TRIGGER iam_staff_login_invitations_no_delete BEFORE DELETE ON iam_staff_login_invitations FOR EACH ROW EXECUTE FUNCTION iam_membership_preserve();
CREATE TRIGGER iam_staff_login_invitation_history_no_change BEFORE UPDATE OR DELETE ON iam_staff_login_invitation_history FOR EACH ROW EXECUTE FUNCTION iam_membership_preserve();
DO $tables$
DECLARE relation text;
BEGIN
 FOREACH relation IN ARRAY ARRAY['iam_staff_login_invitations','iam_staff_login_invitation_history'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',relation);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',relation);
  EXECUTE format('CREATE POLICY tenant_isolation ON %I USING(hms_tenant_visible(tenant_id) AND tenant_id=NULLIF(current_setting(''app.tenant_id'',true),'''')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting(''app.tenant_id'',true),'''')::uuid)',relation);
  EXECUTE format('CREATE TRIGGER %I BEFORE TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION iam_membership_preserve()',relation||'_no_truncate',relation);
  EXECUTE format('CREATE POLICY assignment_target_purpose ON %I AS RESTRICTIVE FOR ALL USING(NULLIF(current_setting(''app.iam_staff_selection'',true),'''') IS NULL) WITH CHECK(NULLIF(current_setting(''app.iam_staff_selection'',true),'''') IS NULL)',relation);
  EXECUTE format('CREATE POLICY assignment_target_delete ON %I AS RESTRICTIVE FOR DELETE USING(NULLIF(current_setting(''app.iam_staff_selection'',true),'''') IS NULL)',relation);
 END LOOP;
END $tables$;
-- The reconciler finds due invitations across tenants through the system
-- pool; it reads only these columns, then settles each under WithTenant.
GRANT SELECT (tenant_id, id, state, next_attempt_at) ON iam_staff_login_invitations TO helivanta_system;
SELECT iam_staff_selection_capture_integrity();
