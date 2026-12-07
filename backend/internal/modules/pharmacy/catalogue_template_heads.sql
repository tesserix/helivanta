SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
DO $$DECLARE choice_definition text;choice_metadata_ok boolean;body text;BEGIN
 IF EXISTS(SELECT 1 FROM unnest(ARRAY['pharmacy_operating_choice_integrity()','pharmacy_stocktake_hospital_integrity()','pharmacy_stocktake_hospital_choice_integrity()','pharmacy_stocktake_source_recovery_integrity()'])seal(signature)
  WHERE NOT EXISTS(SELECT 1 FROM pg_proc p WHERE p.oid=to_regprocedure(seal.signature)AND NOT p.prosecdef AND NOT p.proleakproof AND p.provolatile='s'AND p.proconfig IS NULL
  AND p.prolang=(SELECT oid FROM pg_language WHERE lanname='sql')))THEN
  RAISE EXCEPTION 'pharmacy seal properties changed' USING ERRCODE='23514';
 END IF;
 IF pharmacy_operating_choice_integrity()IS DISTINCT FROM true OR pharmacy_stocktake_hospital_integrity()IS DISTINCT FROM true OR pharmacy_stocktake_source_recovery_integrity()IS DISTINCT FROM true THEN
  RAISE EXCEPTION 'existing pharmacy operating/hospital authority metadata changed' USING ERRCODE='23514';
 END IF;
 SELECT prosrc INTO STRICT body FROM pg_proc WHERE oid=to_regprocedure('pharmacy_stocktake_hospital_integrity()');
 IF body IS DISTINCT FROM format('SELECT COALESCE(pharmacy_operating_choice_integrity()AND pharmacy_stocktake_source_recovery_integrity()AND pharmacy_stocktake_hospital_support_state()=%L::jsonb,false)',pharmacy_stocktake_hospital_support_state()::text)THEN
  RAISE EXCEPTION 'hospital source seal predecessor changed' USING ERRCODE='23514';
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

CREATE TABLE pharmacy_catalogue_template_heads (
 tenant_id uuid NOT NULL,
 outlet_id uuid NOT NULL,
 id uuid NOT NULL CHECK (substring(id::text,15,1)='7'),
 version bigint NOT NULL CHECK (version BETWEEN 1 AND 9007199254740991),
 created_at timestamptz NOT NULL,
 PRIMARY KEY (tenant_id,outlet_id,id),
 FOREIGN KEY (tenant_id,outlet_id,id,version)
  REFERENCES pharmacy_catalogue_template_revisions(tenant_id,outlet_id,template_id,version)
);
ALTER TABLE pharmacy_catalogue_template_heads ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_template_heads FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_catalogue_template_heads
 USING (hms_tenant_visible(tenant_id) AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
 WITH CHECK (pharmacy_outlet_allowed(tenant_id,outlet_id,true));
CREATE INDEX pharmacy_catalogue_template_list ON pharmacy_catalogue_template_heads
 (tenant_id,outlet_id,created_at DESC,id DESC);

CREATE FUNCTION pharmacy_catalogue_template_head_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND (NEW.tenant_id,NEW.outlet_id,NEW.id,NEW.created_at)
  IS DISTINCT FROM (OLD.tenant_id,OLD.outlet_id,OLD.id,OLD.created_at) THEN
  RAISE EXCEPTION 'template projection identity is immutable' USING ERRCODE='23514';
 END IF;
 IF TG_OP='UPDATE' AND NEW.version<=OLD.version THEN
  RAISE EXCEPTION 'template projection cannot move backwards' USING ERRCODE='23514';
 END IF;
 IF NOT EXISTS(SELECT 1 FROM pharmacy_catalogue_template_revisions r
  WHERE (r.tenant_id,r.outlet_id,r.template_id,r.version)=(NEW.tenant_id,NEW.outlet_id,NEW.id,1)
   AND r.created_at=NEW.created_at) THEN
  RAISE EXCEPTION 'template projection requires its original creation anchor' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_template_head_guard BEFORE INSERT OR UPDATE ON pharmacy_catalogue_template_heads
 FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_template_head_guard();
CREATE TRIGGER pharmacy_catalogue_template_head_immutable BEFORE DELETE OR TRUNCATE ON pharmacy_catalogue_template_heads
 FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();

CREATE FUNCTION pharmacy_catalogue_template_head_record() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE original_created_at timestamptz;
BEGIN
 SELECT created_at INTO STRICT original_created_at FROM pharmacy_catalogue_template_revisions
  WHERE (tenant_id,outlet_id,template_id,version)=(NEW.tenant_id,NEW.outlet_id,NEW.template_id,1);
 INSERT INTO pharmacy_catalogue_template_heads(tenant_id,outlet_id,id,version,created_at)
  VALUES(NEW.tenant_id,NEW.outlet_id,NEW.template_id,NEW.version,original_created_at)
  ON CONFLICT(tenant_id,outlet_id,id) DO UPDATE SET version=EXCLUDED.version
   WHERE pharmacy_catalogue_template_heads.version<EXCLUDED.version;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_template_head_record AFTER INSERT ON pharmacy_catalogue_template_revisions
 FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_template_head_record();

-- Restrictive tenant policies also apply to the non-BYPASS schema owner.
-- Owner maintenance is confined to this DDL transaction. Runtime sessions wait
-- on its table locks and never observe a committed owner bypass or new grant.
DO $$BEGIN
 IF current_user='hms_app' OR EXISTS(
  SELECT 1 FROM pg_class c WHERE c.oid IN('pharmacy_catalogue_template_revisions'::regclass,'pharmacy_catalogue_template_heads'::regclass)
   AND NOT pg_has_role((SELECT oid FROM pg_roles WHERE rolname=current_user),c.relowner,'USAGE')) THEN
  RAISE EXCEPTION 'template backfill requires the existing table owner' USING ERRCODE='42501';
 END IF;
END $$;
ALTER TABLE pharmacy_catalogue_template_revisions NO FORCE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_template_heads NO FORCE ROW LEVEL SECURITY;

INSERT INTO pharmacy_catalogue_template_heads(tenant_id,outlet_id,id,version,created_at)
 SELECT latest.tenant_id,latest.outlet_id,latest.template_id,latest.version,original.created_at
 FROM(SELECT tenant_id,outlet_id,template_id,max(version)AS version
  FROM pharmacy_catalogue_template_revisions GROUP BY tenant_id,outlet_id,template_id)latest
 JOIN pharmacy_catalogue_template_revisions original
  ON(original.tenant_id,original.outlet_id,original.template_id,original.version)
   =(latest.tenant_id,latest.outlet_id,latest.template_id,1);
DO $$BEGIN
 IF EXISTS(SELECT 1 FROM pharmacy_catalogue_template_revisions r
  WHERE NOT EXISTS(SELECT 1 FROM pharmacy_catalogue_template_heads h
   WHERE(h.tenant_id,h.outlet_id,h.id)=(r.tenant_id,r.outlet_id,r.template_id))) THEN
  RAISE EXCEPTION 'template history has no original revision' USING ERRCODE='23514';
 END IF;
END $$;
ALTER TABLE pharmacy_catalogue_template_revisions FORCE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_template_heads FORCE ROW LEVEL SECURITY;

DO $purpose$
DECLARE target text;
BEGIN
 FOREACH target IN ARRAY ARRAY['pharmacy_catalogue_template_heads'] LOOP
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

-- Prior seals were checked before DDL; preserve their recovery dependency.
DO $choice_integrity$DECLARE reviewed jsonb;BEGIN
 reviewed:=pharmacy_stocktake_hospital_choice_state();
 EXECUTE format('CREATE OR REPLACE FUNCTION pharmacy_stocktake_hospital_choice_integrity()RETURNS boolean LANGUAGE sql STABLE AS %L',format('SELECT COALESCE(pharmacy_operating_choice_support()AND pharmacy_stocktake_hospital_choice_state()=%L::jsonb,false)',reviewed::text));
END $choice_integrity$;
DO $hospital_integrity$DECLARE reviewed jsonb;BEGIN
 reviewed:=pharmacy_stocktake_hospital_support_state();
 EXECUTE format('CREATE OR REPLACE FUNCTION pharmacy_stocktake_hospital_integrity()RETURNS boolean LANGUAGE sql STABLE AS %L',format('SELECT COALESCE(pharmacy_operating_choice_integrity()AND pharmacy_stocktake_source_recovery_integrity()AND pharmacy_stocktake_hospital_support_state()=%L::jsonb,false)',reviewed::text));
END $hospital_integrity$;
