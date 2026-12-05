SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';

CREATE OR REPLACE FUNCTION workforce_login_provisional_proof(l workforce_login_links)RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT COALESCE(p->>'capability'='workforce.account_link.provisional'
 AND p->>'kind'='owner' AND (p->>'owner_count')::bigint=1 AND (p->>'owner_membership_id')::uuid IS NOT NULL
 AND p->>'tenant_id'=l.tenant_id::text AND p->>'employer_kind' IN('hospital','pharmacy','supplier') AND p->>'employer_id'=l.hospital_id::text
 AND p->>'staff_id'=l.staff_id::text AND p->>'link_id'=l.id::text
 AND p->>'actor_subject'=l.proposed_by_subject AND p->>'actor_subject'=NULLIF(current_setting('app.workforce_subject',true),'')
 AND l.subject<>l.proposed_by_subject
 AND (p->>'expires_at')::timestamptz>clock_timestamp()
 AND EXISTS(SELECT 1 FROM workforce_hospitals h WHERE h.tenant_id=l.tenant_id AND h.id=l.hospital_id AND h.establishment_kind=p->>'employer_kind')
 -- The topology is rechecked here, not trusted from IAM's evidence: a tenant
 -- with more than one hospital needs two owners (ADR-0044), so it never
 -- admits a provisional link. Hospital writes take the topology lock that the
 -- IAM owner source holds shared for this command.
 AND ((p->>'employer_kind'='hospital' AND (SELECT count(*) FROM workforce_hospitals h WHERE h.tenant_id=l.tenant_id AND h.establishment_kind='hospital')=1) OR (p->>'employer_kind' IN('pharmacy','supplier') AND NOT EXISTS(SELECT 1 FROM workforce_hospitals h WHERE h.tenant_id=l.tenant_id AND h.establishment_kind='hospital') AND (SELECT count(*) FROM workforce_hospitals h WHERE h.tenant_id=l.tenant_id AND h.establishment_kind IN('pharmacy','supplier'))=1)),false)
 FROM (SELECT NULLIF(current_setting('app.workforce_login_provisional_authority',true),'')::jsonb AS p) proof
$$;

CREATE OR REPLACE FUNCTION workforce_login_establishment_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE kind text;current_version bigint;
BEGIN
 SELECT establishment_kind INTO kind FROM workforce_hospitals WHERE tenant_id=NEW.tenant_id AND id=NEW.hospital_id FOR KEY SHARE;
 IF kind IS NULL OR kind NOT IN('hospital','pharmacy','supplier')THEN RAISE EXCEPTION 'account establishment is unavailable' USING ERRCODE='42501';END IF;
 IF kind='hospital' THEN
  IF NEW.independent_staff_version IS NOT NULL THEN RAISE EXCEPTION 'hospital identity uses employment generation' USING ERRCODE='23514';END IF;
 ELSE
  IF NEW.independent_staff_version IS NULL OR NEW.employment_generation_id IS NOT NULL THEN RAISE EXCEPTION 'independent identity requires its own basis' USING ERRCODE='23514';END IF;
  IF TG_OP='INSERT' OR (TG_OP='UPDATE' AND NEW.status='active')THEN
   SELECT version INTO current_version FROM workforce_staff WHERE tenant_id=NEW.tenant_id AND hospital_id=NEW.hospital_id AND id=NEW.staff_id FOR SHARE;
   IF current_version IS DISTINCT FROM NEW.independent_staff_version THEN RAISE EXCEPTION 'Staff identity changed' USING ERRCODE='23514',CONSTRAINT='workforce_independent_identity_changed';END IF;
  END IF;
  IF TG_OP='UPDATE' AND NEW.status IN('active','rejected') AND NOT(OLD.status='pending' AND OLD.version=1 AND NEW.version=2 AND NEW.authorization_mode='single_owner_provisional' AND current_setting('app.workforce_login_link_command',true)='provisional' AND workforce_login_provisional_proof(NEW)) AND (
   EXISTS(SELECT 1 FROM workforce_login_links l JOIN workforce_login_link_history h ON(h.tenant_id,h.hospital_id,h.id)=(l.tenant_id,l.hospital_id,l.id) WHERE l.tenant_id=NEW.tenant_id AND l.hospital_id=NEW.hospital_id AND l.staff_id=NEW.staff_id AND l.subject=NEW.actor_subject AND h.status='active')
   OR EXISTS(SELECT 1 FROM workforce_login_links a JOIN workforce_login_link_history ah ON(ah.tenant_id,ah.hospital_id,ah.id)=(a.tenant_id,a.hospital_id,a.id) JOIN workforce_login_links b ON(b.tenant_id,b.hospital_id,b.staff_id)=(a.tenant_id,a.hospital_id,a.staff_id) JOIN workforce_login_link_history bh ON(bh.tenant_id,bh.hospital_id,bh.id)=(b.tenant_id,b.hospital_id,b.id) WHERE a.tenant_id=NEW.tenant_id AND a.hospital_id=NEW.hospital_id AND a.subject=NEW.proposed_by_subject AND b.subject=NEW.actor_subject AND ah.status='active' AND bh.status='active')
  )THEN RAISE EXCEPTION 'independent person required' USING ERRCODE='23514',CONSTRAINT='workforce_independent_identity_changed';END IF;
 END IF;
 RETURN NEW;
END $$;
