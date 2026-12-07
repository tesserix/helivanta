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

CREATE TABLE pharmacy_catalogue_import_selections (
 id uuid NOT NULL CHECK(substring(id::text,15,1)='7'),
 tenant_id uuid NOT NULL, outlet_id uuid NOT NULL, row_id uuid NOT NULL,
 actor_subject text NOT NULL CHECK(length(btrim(actor_subject)) BETWEEN 1 AND 200),
 expected_version bigint NOT NULL CHECK(expected_version BETWEEN 0 AND 9007199254740990),
 version bigint NOT NULL CHECK(version=expected_version+1),
 preview_version bigint NOT NULL CHECK(preview_version BETWEEN 1 AND 9007199254740991),
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object' AND octet_length(snapshot::text)<=65536),
 created_at timestamptz NOT NULL,
 admission_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,outlet_id,id),
 CONSTRAINT pharmacy_catalogue_selection_version UNIQUE(tenant_id,outlet_id,row_id,version),
 FOREIGN KEY(tenant_id,outlet_id,row_id) REFERENCES pharmacy_catalogue_import_preview_rows(tenant_id,outlet_id,id) ON DELETE RESTRICT,
 CHECK(COALESCE(snapshot->>'id'=id::text AND snapshot->>'tenant_id'=tenant_id::text
  AND snapshot->>'outlet_id'=outlet_id::text AND snapshot->>'row_id'=row_id::text
  AND snapshot->>'actor_subject'=actor_subject AND (snapshot->>'version')::bigint=version
  AND snapshot->>'state'='proposed' AND (snapshot->>'created_at')::timestamptz=created_at
  AND snapshot->>'row_sha256' ~ '^[a-f0-9]{64}$' AND snapshot->>'upload_sha256' ~ '^[a-f0-9]{64}$'
  AND jsonb_typeof(snapshot->'input')='object' AND jsonb_typeof(snapshot->'source')='object'
  AND (snapshot->'input'->>'preview_version')::bigint=preview_version
  AND (snapshot->'input'->>'expected_version')::bigint=expected_version
  AND (snapshot->'input'->>'version_id')::uuid<>'00000000-0000-0000-0000-000000000000'::uuid
  AND (snapshot->'input'->>'formulation_version_id')::uuid<>'00000000-0000-0000-0000-000000000000'::uuid
  AND snapshot->'source'->>'version_id'=snapshot->'input'->>'version_id'
  AND snapshot->'source'->>'formulation_version_id'=snapshot->'input'->>'formulation_version_id'
  AND char_length(btrim(snapshot->'input'->>'reason'))>=5
  AND octet_length(btrim(snapshot->'input'->>'reason'))<=300
  AND snapshot->'input'->>'reason' !~ '[[:cntrl:]]'
  AND (snapshot->'input')-ARRAY['preview_version','expected_version','version_id','formulation_version_id','reason']='{}'::jsonb
  AND snapshot-ARRAY['id','tenant_id','outlet_id','batch_id','preview_id','row_id','actor_subject','version','row_sha256','upload_sha256','state','input','source','created_at']='{}'::jsonb,false))
);
CREATE INDEX pharmacy_catalogue_selection_history ON pharmacy_catalogue_import_selections(tenant_id,outlet_id,row_id,created_at DESC,id DESC);

CREATE FUNCTION pharmacy_catalogue_selection_admit()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE parent pharmacy_catalogue_import_previews; original pharmacy_catalogue_import_preview_rows;
 source pharmacy_catalogue_import_source_state; latest bigint;
BEGIN
 SELECT p.* INTO STRICT parent FROM pharmacy_catalogue_import_previews p
 JOIN pharmacy_catalogue_import_preview_rows r ON(r.tenant_id,r.outlet_id,r.preview_id)=(p.tenant_id,p.outlet_id,p.id)
 WHERE(r.tenant_id,r.outlet_id,r.id)=(NEW.tenant_id,NEW.outlet_id,NEW.row_id);
 SELECT * INTO STRICT source FROM pharmacy_catalogue_import_source_state
 WHERE(tenant_id,outlet_id,batch_id)=(NEW.tenant_id,NEW.outlet_id,parent.batch_id) FOR UPDATE;
 SELECT * INTO STRICT original FROM pharmacy_catalogue_import_preview_rows
 WHERE(tenant_id,outlet_id,id)=(NEW.tenant_id,NEW.outlet_id,NEW.row_id) FOR UPDATE;
 SELECT COALESCE(max(version),0)INTO latest FROM pharmacy_catalogue_import_selections
 WHERE(tenant_id,outlet_id,row_id)=(NEW.tenant_id,NEW.outlet_id,NEW.row_id);
 IF NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_subject',true),'')
  OR NEW.actor_subject<>original.actor_subject OR NEW.actor_subject<>parent.actor_subject
  OR NEW.preview_version<>parent.preview_version OR NEW.expected_version<>latest
  OR NEW.admission_xid<>pg_current_xact_id()
  OR NEW.snapshot->>'batch_id' IS DISTINCT FROM parent.batch_id::text
  OR NEW.snapshot->>'preview_id' IS DISTINCT FROM parent.id::text
  OR NEW.snapshot->>'row_sha256' IS DISTINCT FROM encode(sha256(convert_to(original.snapshot::text,'UTF8')),'hex')
  OR NEW.snapshot->>'upload_sha256' IS DISTINCT FROM parent.snapshot->>'source_sha256'
  OR source.source_status<>'available' OR source.source_version<>parent.source_version
  OR source.source_generation IS DISTINCT FROM parent.source_generation
  OR source.released_generation IS DISTINCT FROM parent.released_generation
  OR source.released_sha256 IS DISTINCT FROM parent.snapshot->>'source_sha256'
  OR parent.preview_version<>(SELECT max(preview_version)FROM pharmacy_catalogue_import_previews
    WHERE(tenant_id,outlet_id,batch_id)=(parent.tenant_id,parent.outlet_id,parent.batch_id)) THEN
  RAISE EXCEPTION 'invalid catalogue selection admission' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_selection_admit BEFORE INSERT ON pharmacy_catalogue_import_selections
 FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_selection_admit();
ALTER TABLE pharmacy_catalogue_import_selections ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_import_selections FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_catalogue_import_selections
 USING(hms_tenant_visible(tenant_id)AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
 WITH CHECK(pharmacy_outlet_allowed(tenant_id,outlet_id,true));
CREATE POLICY selection_actor ON pharmacy_catalogue_import_selections AS RESTRICTIVE
 USING(actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''))
 WITH CHECK(actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''));
CREATE TRIGGER pharmacy_catalogue_selection_audit AFTER INSERT ON pharmacy_catalogue_import_selections
 FOR EACH ROW EXECUTE FUNCTION audit_record_change();
CREATE TRIGGER pharmacy_catalogue_selection_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON pharmacy_catalogue_import_selections
 FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();

DO $purpose$
DECLARE target text;
BEGIN
 FOREACH target IN ARRAY ARRAY['pharmacy_catalogue_import_selections'] LOOP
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

-- Seals were checked before DDL; the hospital seal regains the 0070 recovery check 0074 dropped.
DO $choice_integrity$DECLARE reviewed jsonb;BEGIN
 reviewed:=pharmacy_stocktake_hospital_choice_state();
 EXECUTE format('CREATE OR REPLACE FUNCTION pharmacy_stocktake_hospital_choice_integrity()RETURNS boolean LANGUAGE sql STABLE AS %L',format('SELECT COALESCE(pharmacy_operating_choice_support()AND pharmacy_stocktake_hospital_choice_state()=%L::jsonb,false)',reviewed::text));
END $choice_integrity$;
DO $hospital_integrity$DECLARE reviewed jsonb;BEGIN
 reviewed:=pharmacy_stocktake_hospital_support_state();
 EXECUTE format('CREATE OR REPLACE FUNCTION pharmacy_stocktake_hospital_integrity()RETURNS boolean LANGUAGE sql STABLE AS %L',format('SELECT COALESCE(pharmacy_operating_choice_integrity()AND pharmacy_stocktake_source_recovery_integrity()AND pharmacy_stocktake_hospital_support_state()=%L::jsonb,false)',reviewed::text));
END $hospital_integrity$;
