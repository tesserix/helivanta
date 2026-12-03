SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';

-- #1948 slice 3, ADR-0044 ORG-D7 amendment: the single-owner provisional link.
-- A sole owner's own proposal (v1 pending) is admitted by that owner as v2
-- `active` with authorization_mode single_owner_provisional. It takes effect
-- like any active link, so no effect consumer changes. Review is still owed:
-- v2 -> v3 `active` (approved) or `rejected` (ends the link) by a different,
-- independent reviewer under the unchanged second-person check. Provisional
-- admission is a distinct outcome; it never passes as a review.
-- A column, not a table: every workforce_ tenant table is sealed into the
-- assignment and operating selection inventories.
ALTER TABLE workforce_login_links ADD COLUMN authorization_mode text NOT NULL DEFAULT 'independent_review'
 CHECK(authorization_mode IN('independent_review','single_owner_provisional'));

-- The evidence Workforce receives from IAM inside the guarded owner-source
-- callback. Without it, nothing is provisional.
CREATE FUNCTION workforce_login_provisional_proof(l workforce_login_links)RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT COALESCE(p->>'capability'='workforce.account_link.provisional'
 AND p->>'kind'='owner' AND (p->>'owner_count')::bigint=1 AND (p->>'owner_membership_id')::uuid IS NOT NULL
 AND p->>'tenant_id'=l.tenant_id::text AND p->>'employer_kind'='hospital' AND p->>'employer_id'=l.hospital_id::text
 AND p->>'staff_id'=l.staff_id::text AND p->>'link_id'=l.id::text
 AND p->>'actor_subject'=l.proposed_by_subject AND p->>'actor_subject'=NULLIF(current_setting('app.workforce_subject',true),'')
 AND l.subject<>l.proposed_by_subject
 AND (p->>'expires_at')::timestamptz>clock_timestamp()
 AND EXISTS(SELECT 1 FROM workforce_hospitals h WHERE h.tenant_id=l.tenant_id AND h.id=l.hospital_id AND h.establishment_kind='hospital')
 -- The topology is rechecked here, not trusted from IAM's evidence: a tenant
 -- with more than one hospital needs two owners (ADR-0044), so it never
 -- admits a provisional link. Hospital writes take the topology lock that the
 -- IAM owner source holds shared for this command.
 AND (SELECT count(*) FROM workforce_hospitals h WHERE h.tenant_id=l.tenant_id AND h.establishment_kind='hospital')=1,false)
 FROM (SELECT NULLIF(current_setting('app.workforce_login_provisional_authority',true),'')::jsonb AS p) proof
$$;

CREATE OR REPLACE FUNCTION workforce_login_link_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE command text := current_setting('app.workforce_login_link_command',true);
 provisional boolean := NEW.authorization_mode='single_owner_provisional';
BEGIN
 IF NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.workforce_subject',true),'') THEN
  RAISE EXCEPTION 'login link actor must be authenticated' USING ERRCODE='23514';
 END IF;
 IF TG_OP='INSERT' THEN
  IF command IS DISTINCT FROM 'manage' OR NEW.status<>'pending' OR NEW.version<>1
    OR NEW.proposed_by_subject<>NEW.actor_subject OR NEW.reason<>NEW.proposal_reason
    OR (provisional AND NOT workforce_login_provisional_proof(NEW)) THEN
   RAISE EXCEPTION 'login link starts as an attributable proposal' USING ERRCODE='23514';
  END IF;
  NEW.created_at:=clock_timestamp(); NEW.updated_at:=NEW.created_at;
 ELSE
  IF OLD.status NOT IN ('pending','active') OR NEW.version<>OLD.version+1
    OR (to_jsonb(NEW)-ARRAY['status','version','actor_subject','reason','updated_at']) IS DISTINCT FROM
       (to_jsonb(OLD)-ARRAY['status','version','actor_subject','reason','updated_at']) THEN
   RAISE EXCEPTION 'login link proposal is immutable and versions advance once' USING ERRCODE='23514';
  END IF;
  IF provisional AND OLD.status='pending' THEN
   -- The sole owner's admission of their own proposal: v1 -> v2, same transaction.
   IF NEW.status<>'active' OR OLD.version<>1 OR command IS DISTINCT FROM 'provisional'
     OR NEW.actor_subject<>NEW.proposed_by_subject OR NEW.reason<>NEW.proposal_reason
     OR NOT workforce_login_provisional_proof(NEW) THEN
    RAISE EXCEPTION 'single-owner admission needs sole-owner evidence' USING ERRCODE='23514',CONSTRAINT='workforce_login_link_provisional';
   END IF;
  ELSIF NEW.status IN ('active','rejected') THEN
   -- The second-person check is the same for a provisional link: never the
   -- proposer, never the linked account.
   IF NOT (OLD.status='pending' OR (provisional AND OLD.status='active' AND OLD.version=2))
     OR command IS DISTINCT FROM 'review'
     OR NEW.actor_subject IN (NEW.proposed_by_subject,NEW.subject) THEN
    RAISE EXCEPTION 'login link needs an independent reviewer' USING ERRCODE='23514';
   END IF;
  ELSIF NEW.status='withdrawn' THEN
   IF OLD.status<>'pending' OR command IS DISTINCT FROM 'manage' OR NEW.actor_subject<>NEW.proposed_by_subject THEN
    RAISE EXCEPTION 'only the proposer withdraws a pending link' USING ERRCODE='23514';
   END IF;
  ELSIF NEW.status='revoked' THEN
   IF command IS DISTINCT FROM 'manage' AND command IS DISTINCT FROM 'inactivate' THEN
    RAISE EXCEPTION 'link revocation requires authority' USING ERRCODE='23514';
   END IF;
   IF command='inactivate' AND (NEW.reason<>'Staff made inactive' OR NOT EXISTS (
      SELECT 1 FROM workforce_staff WHERE (tenant_id,hospital_id,id)=(NEW.tenant_id,NEW.hospital_id,NEW.staff_id) AND employment_status='inactive')) THEN
    RAISE EXCEPTION 'automatic revocation requires inactive staff' USING ERRCODE='23514';
   END IF;
  ELSE
   RAISE EXCEPTION 'invalid login link transition' USING ERRCODE='23514';
  END IF;
  NEW.updated_at:=GREATEST(clock_timestamp(),OLD.updated_at+interval '1 microsecond');
 END IF;
 IF NEW.status IN ('pending','active') AND NOT EXISTS (
  SELECT 1 FROM workforce_staff WHERE (tenant_id,hospital_id,id)=(NEW.tenant_id,NEW.hospital_id,NEW.staff_id) AND employment_status='active') THEN
  RAISE EXCEPTION 'login link requires active staff' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;

-- A provisional proposal never commits unadmitted: it is admitted, or the
-- whole transaction (link, notice, audit) rolls back.
CREATE FUNCTION workforce_login_provisional_settled() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE previous text := current_setting('app.workforce_login_link_access',true); waiting boolean;
BEGIN
 PERFORM set_config('app.workforce_login_link_access','authorized',true);
 SELECT EXISTS(SELECT 1 FROM workforce_login_links WHERE (tenant_id,hospital_id,id)=(NEW.tenant_id,NEW.hospital_id,NEW.id) AND status='pending') INTO waiting;
 PERFORM set_config('app.workforce_login_link_access',COALESCE(previous,''),true);
 IF waiting THEN
  RAISE EXCEPTION 'a provisional proposal must be admitted in its own transaction' USING ERRCODE='23514',CONSTRAINT='workforce_login_link_provisional';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER workforce_login_provisional_settled AFTER INSERT ON workforce_login_links
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.authorization_mode='single_owner_provisional')
 EXECUTE FUNCTION workforce_login_provisional_settled();

-- The admission is attributable in the Workforce audit trail: the mode, and at
-- admission the sole owner's IAM membership the guard has just verified as the
-- proof. Identifiers only; no account or contact data.
CREATE OR REPLACE FUNCTION workforce_login_link_record() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE changes jsonb := jsonb_build_object('staff_id',NEW.staff_id,'version',NEW.version,'status',NEW.status);
BEGIN
 INSERT INTO workforce_login_link_history(tenant_id,hospital_id,id,version,status,actor_subject,reason,created_at)
 VALUES(NEW.tenant_id,NEW.hospital_id,NEW.id,NEW.version,NEW.status,NEW.actor_subject,NEW.reason,NEW.updated_at);
 IF NEW.authorization_mode='single_owner_provisional' THEN
  changes:=changes||jsonb_build_object('authorization_mode',NEW.authorization_mode);
  IF TG_OP='UPDATE' AND OLD.status='pending' AND NEW.status='active' THEN
   changes:=changes||jsonb_build_object('owner_membership_id',
    (NULLIF(current_setting('app.workforce_login_provisional_authority',true),'')::jsonb->>'owner_membership_id')::uuid);
  END IF;
 END IF;
 INSERT INTO workforce_audit(tenant_id,hospital_id,actor_subject,action,resource_id,changes)
 VALUES(NEW.tenant_id,NEW.hospital_id,NEW.actor_subject,'workforce.login_link.changed',NEW.id,changes);
 RETURN NULL;
END $$;
