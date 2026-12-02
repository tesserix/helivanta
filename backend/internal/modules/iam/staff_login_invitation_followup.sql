SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
-- Follow-up actions on a sign-in invitation (#1948 slice 2): cancel, invite
-- again, and give access by the current administrator. This only widens the
-- state machine of the 0062 ledger; tables, RLS and the no-delete triggers
-- stay as 0062 made them.

-- Replace the three CHECKs that name the state list, found by definition so
-- the migration does not depend on generated constraint names.
DO $checks$
DECLARE c record;
BEGIN
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='iam_staff_login_invitations'::regclass AND contype='c' AND pg_get_constraintdef(oid) ~ '(^|[^a-z_])state([^a-z_]|$)' LOOP
  EXECUTE format('ALTER TABLE iam_staff_login_invitations DROP CONSTRAINT %I',c.conname);
 END LOOP;
END $checks$;
-- A cancelled invitation keeps the revocation the identity owner is asked to
-- apply, so a lost answer is retried by an administrator's own request with
-- the same ID, and the owner never revokes a newer delivery for it.
ALTER TABLE iam_staff_login_invitations
 ADD COLUMN revocation_id uuid CHECK(revocation_id::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$'),
 ADD COLUMN revoked_at timestamptz,
 -- The state a resend or an invite again returns to when the owner refuses it.
 ADD COLUMN resume_state text CHECK(resume_state IN('sent','cancelled'));

ALTER TABLE iam_staff_login_invitations
 ADD CONSTRAINT iam_staff_login_invitations_state_check CHECK(state IN('sending','unresolved','account_created','sent','joined','needs_admin','expired','cancelled','rejected','abandoned','unconfirmed')),
 ADD CONSTRAINT iam_staff_login_invitations_subject_check CHECK(state NOT IN('account_created','sent','joined','needs_admin','expired','cancelled') OR account_subject IS NOT NULL),
 ADD CONSTRAINT iam_staff_login_invitations_validity_check CHECK(state NOT IN('sent','joined','needs_admin','expired') OR valid_until IS NOT NULL),
 ADD CONSTRAINT iam_staff_login_invitations_revocation_check CHECK((state<>'cancelled' OR revocation_id IS NOT NULL) AND (revoked_at IS NULL OR revocation_id IS NOT NULL));

CREATE OR REPLACE FUNCTION iam_staff_login_invitation_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE actor text:=NULLIF(current_setting('app.actor_subject',true),'');
BEGIN
 -- Authority is checked in Go inside the same transaction; this pins
 -- attribution and the legal state machine.
 IF actor IS NULL THEN
  RAISE EXCEPTION 'attributed actor required' USING ERRCODE='23514';
 END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.inviter_subject IS DISTINCT FROM actor OR NEW.state<>'sending' OR NEW.version<>1 OR NEW.account_subject IS NOT NULL OR NEW.valid_until IS NOT NULL
   OR NEW.revocation_id IS NOT NULL OR NEW.revoked_at IS NOT NULL OR NEW.resume_state IS NOT NULL THEN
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
  ('sending','unresolved'),('sending','account_created'),('sending','sent'),('sending','rejected'),('sending','abandoned'),('sending','unconfirmed'),('sending','cancelled'),
  ('unresolved','account_created'),('unresolved','sent'),('unresolved','rejected'),('unresolved','abandoned'),('unresolved','unconfirmed'),('unresolved','cancelled'),
  ('account_created','sent'),('account_created','unresolved'),('account_created','unconfirmed'),
  ('sent','sending'),('sent','joined'),('sent','needs_admin'),('sent','expired'),('sent','cancelled'),
  ('expired','sending'),('expired','cancelled'),
  ('needs_admin','joined'),('needs_admin','cancelled'),
  ('cancelled','sending')) THEN
  RAISE EXCEPTION 'illegal invitation transition' USING ERRCODE='23514';
 END IF;
 -- needs_admin is no longer final: the current administrator may give access
 -- or cancel it. joined, rejected, abandoned and unconfirmed still are.
 IF OLD.state IN('joined','rejected','abandoned','unconfirmed') THEN
  RAISE EXCEPTION 'a settled invitation is final' USING ERRCODE='23514';
 END IF;
 -- A cancelled invitation re-opens only as an invite again, with the owner's
 -- revoke confirmed; a refused one returns to cancelled with its own revocation.
 IF NEW.state<>OLD.state AND OLD.state='cancelled' AND (OLD.revoked_at IS NULL OR NEW.resume_state IS DISTINCT FROM 'cancelled') THEN
  RAISE EXCEPTION 'invite again needs a confirmed revocation' USING ERRCODE='23514';
 END IF;
 IF NEW.state='cancelled' AND OLD.state IN('sending','unresolved') AND (OLD.resume_state IS DISTINCT FROM 'cancelled' OR NEW.revocation_id IS DISTINCT FROM OLD.revocation_id) THEN
  RAISE EXCEPTION 'only a refused invite again returns to cancelled' USING ERRCODE='23514';
 END IF;
 -- A revocation is chosen once, when a sent, expired or waiting invitation is
 -- cancelled, and the owner's confirmation is recorded once for it.
 IF NEW.revocation_id IS DISTINCT FROM OLD.revocation_id AND NOT (NEW.state='cancelled' AND OLD.state IN('sent','expired','needs_admin') AND NEW.revocation_id IS NOT NULL) THEN
  RAISE EXCEPTION 'a revocation is chosen only when an invitation is cancelled' USING ERRCODE='23514';
 END IF;
 IF NEW.revoked_at IS DISTINCT FROM OLD.revoked_at AND NOT (
   (NEW.state='cancelled' AND OLD.state IN('sent','expired','needs_admin') AND NEW.revoked_at IS NULL)
   OR (NEW.state='cancelled' AND OLD.state='cancelled' AND OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)) THEN
  RAISE EXCEPTION 'a revocation is confirmed once, for the cancelled invitation' USING ERRCODE='23514';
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
