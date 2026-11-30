SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
-- #1767: signup intake (onboarding_profile) stays as it was submitted, because the provisioner's
-- workspace replay compares against it; pharmacy_organizations already refuses every UPDATE, so
-- intake is write-once. The owner's current details live here and are versioned.
-- A new pharmacy tenant table joins the sealed operating and hospital stocktake purpose inventories,
-- following 0077: check the seals first, add the same restrictive purpose policies, then re-seal.
DO $$DECLARE choice_definition text;choice_metadata_ok boolean;BEGIN
 IF pharmacy_operating_choice_integrity()IS DISTINCT FROM true OR pharmacy_stocktake_hospital_integrity()IS DISTINCT FROM true THEN
  RAISE EXCEPTION 'existing pharmacy operating/hospital authority metadata changed' USING ERRCODE='23514';
 END IF;
 -- The hospital seal above authenticates this definition. Its runtime support
 -- probe forbids TRUNCATE for app roles, so it cannot run as the schema owner.
 SELECT prosrc INTO choice_definition FROM pg_proc WHERE oid=to_regprocedure('pharmacy_stocktake_hospital_choice_integrity()');
 IF choice_definition IS NULL OR position('pharmacy_operating_choice_support()'IN choice_definition)=0 THEN
  RAISE EXCEPTION 'unexpected pharmacy choice integrity definition' USING ERRCODE='23514';
 END IF;
 EXECUTE replace(choice_definition,'pharmacy_operating_choice_support()','pharmacy_operating_choice_integrity()') INTO choice_metadata_ok;
 IF choice_metadata_ok IS DISTINCT FROM true THEN
  RAISE EXCEPTION 'existing pharmacy choice authority metadata changed' USING ERRCODE='23514';
 END IF;
END $$;

CREATE TABLE pharmacy_business_profiles (
  tenant_id uuid NOT NULL,
  pharmacy_id uuid NOT NULL,
  profile jsonb NOT NULL CHECK (jsonb_typeof(profile)='object' AND octet_length(profile::text)<=8192),
  version bigint NOT NULL CHECK (version >= 1),
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  PRIMARY KEY (tenant_id, pharmacy_id),
  FOREIGN KEY (tenant_id, pharmacy_id) REFERENCES pharmacy_organizations (tenant_id, id)
);

-- The database owns the sequence: a first profile is version 1 and each change is exactly the next one.
CREATE FUNCTION pharmacy_business_profile_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NEW.version <> 1 THEN
      RAISE EXCEPTION 'a first business profile is version 1' USING ERRCODE='23514';
    END IF;
  ELSIF NEW.version <> OLD.version + 1 OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id OR NEW.pharmacy_id IS DISTINCT FROM OLD.pharmacy_id THEN
    RAISE EXCEPTION 'business profile changes take the next version of the same pharmacy' USING ERRCODE='23514';
  END IF;
  NEW.updated_at := clock_timestamp();
  RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_business_profile_version BEFORE INSERT OR UPDATE ON pharmacy_business_profiles
  FOR EACH ROW EXECUTE FUNCTION pharmacy_business_profile_version();
CREATE TRIGGER pharmacy_business_profile_retained BEFORE DELETE OR TRUNCATE ON pharmacy_business_profiles
  FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();

-- Signup intake is the first current profile, whoever inserts the organisation (an older initializer included).
CREATE FUNCTION pharmacy_business_profile_from_intake() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.onboarding_profile IS NOT NULL THEN
    INSERT INTO pharmacy_business_profiles (tenant_id, pharmacy_id, profile, version) VALUES (NEW.tenant_id, NEW.id, NEW.onboarding_profile, 1);
  END IF;
  RETURN NULL;
END $$;
CREATE TRIGGER pharmacy_business_profile_from_intake AFTER INSERT ON pharmacy_organizations
  FOR EACH ROW EXECUTE FUNCTION pharmacy_business_profile_from_intake();

-- Existing intake becomes version 1. The owner is subject to forced RLS and sees no tenant here,
-- so the backfill lifts it on the source for this one statement, before the new table's RLS exists.
ALTER TABLE pharmacy_organizations NO FORCE ROW LEVEL SECURITY;
INSERT INTO pharmacy_business_profiles (tenant_id, pharmacy_id, profile, version)
  SELECT tenant_id, id, onboarding_profile, 1 FROM pharmacy_organizations WHERE onboarding_profile IS NOT NULL;
ALTER TABLE pharmacy_organizations FORCE ROW LEVEL SECURITY;

ALTER TABLE pharmacy_business_profiles ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_business_profiles FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_business_profiles
  USING (hms_tenant_visible(tenant_id) AND tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

DO $purpose$
DECLARE target text;
BEGIN
 FOREACH target IN ARRAY ARRAY['pharmacy_business_profiles'] LOOP
  EXECUTE format($policy$CREATE POLICY operating_choice_purpose ON %I AS RESTRICTIVE
   USING(hms_tenant_visible(tenant_id)AND COALESCE(current_setting('app.pharmacy_operating_choices',true),'')='')
   WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid AND COALESCE(current_setting('app.pharmacy_operating_choices',true),'')='')$policy$,target);
  EXECUTE format($policy$CREATE POLICY operating_choice_delete ON %I AS RESTRICTIVE FOR DELETE
   USING(hms_tenant_visible(tenant_id)AND COALESCE(current_setting('app.pharmacy_operating_choices',true),'')='')$policy$,target);
  EXECUTE format($policy$CREATE POLICY hospital_stocktake_choice_purpose ON %I AS RESTRICTIVE
   USING(hms_tenant_visible(tenant_id)AND COALESCE(current_setting('app.pharmacy_stocktake_choices',true),'')='')
   WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid AND COALESCE(current_setting('app.pharmacy_stocktake_choices',true),'')='')$policy$,target);
  EXECUTE format($policy$CREATE POLICY hospital_stocktake_choice_delete ON %I AS RESTRICTIVE FOR DELETE
   USING(hms_tenant_visible(tenant_id)AND COALESCE(current_setting('app.pharmacy_stocktake_choices',true),'')='')$policy$,target);
 END LOOP;
END $purpose$;

-- Extend the checked purpose inventory only after validating its existing fingerprint.
DO $integrity$
DECLARE policies text;functions text;policy_count bigint;
BEGIN
 SELECT string_agg(format('(%L::regclass,%L,%L)',p.polrelid::regclass::text,p.polname,md5(p.polcmd::text||p.polpermissive::text||p.polroles::text||COALESCE(pg_get_expr(p.polqual,p.polrelid),'')||COALESCE(pg_get_expr(p.polwithcheck,p.polrelid),''))),','),count(*)INTO policies,policy_count
 FROM pg_policy p JOIN pg_class c ON c.oid=p.polrelid JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname=current_schema()AND(c.relname IN('pharmacy_organizations','pharmacy_outlets')OR starts_with(c.relname,'pharmacy_')AND p.polname IN('operating_choice_purpose','operating_choice_delete'));
 SELECT string_agg(format('(%L,%L)',p.oid::regprocedure::text,md5(pg_get_functiondef(p.oid))),',')INTO functions FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE n.nspname=current_schema()AND p.proname='pharmacy_operating_choice_context';
 EXECUTE format($definition$CREATE OR REPLACE FUNCTION pharmacy_operating_choice_integrity()RETURNS boolean LANGUAGE sql STABLE AS $body$
 SELECT NOT EXISTS(SELECT 1 FROM(VALUES %s)expected(relation,name,digest)LEFT JOIN pg_policy p ON p.polrelid=expected.relation AND p.polname=expected.name
 WHERE p.oid IS NULL OR md5(p.polcmd::text||p.polpermissive::text||p.polroles::text||COALESCE(pg_get_expr(p.polqual,p.polrelid),'')||COALESCE(pg_get_expr(p.polwithcheck,p.polrelid),''))<>expected.digest)
 AND(SELECT count(*)FROM pg_policy p JOIN pg_class c ON c.oid=p.polrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=current_schema()AND(c.relname IN('pharmacy_organizations','pharmacy_outlets')OR starts_with(c.relname,'pharmacy_')AND p.polname IN('operating_choice_purpose','operating_choice_delete')))=%s
 AND NOT EXISTS(SELECT 1 FROM(VALUES %s)expected(name,digest)LEFT JOIN pg_proc p ON p.oid=to_regprocedure(expected.name)WHERE p.oid IS NULL OR md5(pg_get_functiondef(p.oid))<>expected.digest)
 $body$ $definition$,policies,policy_count,functions);
END $integrity$;

-- The old seals were checked before DDL. Refresh only after the reviewed owner metadata extension.
DO $choice_integrity$DECLARE reviewed jsonb;BEGIN
 reviewed:=pharmacy_stocktake_hospital_choice_state();
 EXECUTE format('CREATE OR REPLACE FUNCTION pharmacy_stocktake_hospital_choice_integrity()RETURNS boolean LANGUAGE sql STABLE AS %L',format('SELECT COALESCE(pharmacy_operating_choice_support()AND pharmacy_stocktake_hospital_choice_state()=%L::jsonb,false)',reviewed::text));
END $choice_integrity$;
DO $hospital_integrity$DECLARE reviewed jsonb;BEGIN
 reviewed:=pharmacy_stocktake_hospital_support_state();
 EXECUTE format('CREATE OR REPLACE FUNCTION pharmacy_stocktake_hospital_integrity()RETURNS boolean LANGUAGE sql STABLE AS %L',format('SELECT COALESCE(pharmacy_operating_choice_integrity()AND pharmacy_stocktake_hospital_support_state()=%L::jsonb,false)',reviewed::text));
END $hospital_integrity$;
