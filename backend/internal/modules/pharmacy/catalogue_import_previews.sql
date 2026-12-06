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

CREATE TABLE pharmacy_catalogue_import_previews (
 id uuid NOT NULL CHECK(substring(id::text,15,1)='7'),
 tenant_id uuid NOT NULL, outlet_id uuid NOT NULL, batch_id uuid NOT NULL, file_id uuid NOT NULL,
 source_version bigint NOT NULL CHECK(source_version BETWEEN 1 AND 9007199254740991),
 source_generation bigint NOT NULL CHECK(source_generation>0),
 released_generation bigint NOT NULL CHECK(released_generation>0),
 expected_preview_version bigint NOT NULL CHECK(expected_preview_version BETWEEN 0 AND 9007199254740990),
 preview_version bigint NOT NULL CHECK(preview_version=expected_preview_version+1),
 actor_subject text NOT NULL CHECK(length(btrim(actor_subject)) BETWEEN 1 AND 200),
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),
 created_at timestamptz NOT NULL,
 admission_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,outlet_id,id),
 UNIQUE(tenant_id,outlet_id,batch_id,preview_version),
 FOREIGN KEY(tenant_id,outlet_id,batch_id,file_id) REFERENCES pharmacy_catalogue_import_batches(tenant_id,outlet_id,id,file_id),
 CHECK(COALESCE(snapshot->>'id'=id::text AND snapshot->>'batch_id'=batch_id::text AND snapshot->>'outlet_id'=outlet_id::text AND snapshot->>'file_id'=file_id::text
  AND (snapshot->>'source_version')::bigint=source_version AND (snapshot->>'preview_version')::bigint=preview_version
  AND snapshot->>'actor_subject'=actor_subject AND snapshot->>'status'='staged'
  AND snapshot->>'parser_version'='catalogue-source-v1' AND snapshot->>'staging_version'='catalogue-staging-v1'
  AND snapshot->>'source_sha256' ~ '^[a-f0-9]{64}$' AND snapshot->>'mapping_sha256' ~ '^[a-f0-9]{64}$'
  AND length(snapshot->>'sheet_name') BETWEEN 0 AND 256 AND (snapshot->>'sheet_name') !~ '[[:cntrl:]]'
  AND jsonb_typeof(snapshot->'columns')='array' AND jsonb_array_length(snapshot->'columns') BETWEEN 1 AND 64
  AND (snapshot->>'row_count')::integer BETWEEN 0 AND 10000 AND (snapshot->>'ignored_blank_rows')::integer BETWEEN 0 AND 10000
  AND (snapshot->>'blocking_row_count')::integer BETWEEN 0 AND (snapshot->>'row_count')::integer
  AND (snapshot->>'created_at')::timestamptz=created_at,false))
);
CREATE INDEX pharmacy_catalogue_import_preview_history ON pharmacy_catalogue_import_previews(tenant_id,outlet_id,batch_id,created_at DESC,id DESC);

CREATE TABLE pharmacy_catalogue_import_preview_rows (
 id uuid NOT NULL CHECK(substring(id::text,15,1)='7'),
 tenant_id uuid NOT NULL, outlet_id uuid NOT NULL, preview_id uuid NOT NULL,
 actor_subject text NOT NULL,
 source_row integer NOT NULL CHECK(source_row BETWEEN 2 AND 1048576),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object' AND octet_length(snapshot::text)<=2000000),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,outlet_id,id),
 UNIQUE(tenant_id,outlet_id,preview_id,source_row),
 FOREIGN KEY(tenant_id,outlet_id,preview_id) REFERENCES pharmacy_catalogue_import_previews(tenant_id,outlet_id,id),
 CHECK(COALESCE(snapshot->>'id'=id::text AND snapshot->>'preview_id'=preview_id::text AND (snapshot->>'source_row')::integer=source_row
  AND jsonb_typeof(snapshot->'local_code')='string' AND octet_length(snapshot->>'local_code')<=4096
  AND jsonb_typeof(snapshot->'fields')='array' AND jsonb_array_length(snapshot->'fields') BETWEEN 0 AND 64
  AND jsonb_typeof(snapshot->'source_issues')='array' AND jsonb_array_length(snapshot->'source_issues')<=256
  AND jsonb_typeof(snapshot->'concerns')='array' AND jsonb_array_length(snapshot->'concerns')<=64
  AND (snapshot->>'created_at')::timestamptz=created_at,false))
);
CREATE INDEX pharmacy_catalogue_import_preview_row_page ON pharmacy_catalogue_import_preview_rows(tenant_id,outlet_id,preview_id,created_at DESC,id DESC);

CREATE FUNCTION pharmacy_catalogue_preview_admit() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE source pharmacy_catalogue_import_source_state; origin pharmacy_catalogue_import_batches; latest bigint;
BEGIN
 SELECT * INTO STRICT source FROM pharmacy_catalogue_import_source_state WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND batch_id=NEW.batch_id FOR UPDATE;
 SELECT * INTO STRICT origin FROM pharmacy_catalogue_import_batches WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND id=NEW.batch_id;
 SELECT COALESCE(max(preview_version),0) INTO latest FROM pharmacy_catalogue_import_previews WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND batch_id=NEW.batch_id;
 IF source.source_status<>'available' OR source.source_version<>NEW.source_version OR source.file_id<>NEW.file_id
  OR source.source_generation IS DISTINCT FROM NEW.source_generation OR source.released_generation IS DISTINCT FROM NEW.released_generation
  OR source.source_inspector_version IS DISTINCT FROM 'catalogue-source-v1' OR source.released_sha256 IS DISTINCT FROM origin.sha256
  OR NEW.snapshot->>'source_sha256' IS DISTINCT FROM origin.sha256 OR NOT(origin.content_type='text/csv' AND NEW.snapshot->>'sheet_name'='' OR source.sheet_names ? (NEW.snapshot->>'sheet_name'))
  OR latest<>NEW.expected_preview_version OR NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_subject',true),'')
  OR NEW.admission_xid<>pg_current_xact_id() THEN
  RAISE EXCEPTION 'invalid catalogue preview admission' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_preview_admit BEFORE INSERT ON pharmacy_catalogue_import_previews FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_preview_admit();

CREATE FUNCTION pharmacy_catalogue_preview_row_admit() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE parent pharmacy_catalogue_import_previews;
BEGIN
 SELECT * INTO STRICT parent FROM pharmacy_catalogue_import_previews WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND id=NEW.preview_id;
 IF parent.admission_xid<>pg_current_xact_id() OR parent.actor_subject<>NEW.actor_subject OR parent.created_at<>NEW.created_at
  OR NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_subject',true),'') THEN
  RAISE EXCEPTION 'catalogue preview rows require the original admission' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_preview_row_admit BEFORE INSERT ON pharmacy_catalogue_import_preview_rows FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_preview_row_admit();

CREATE FUNCTION pharmacy_catalogue_preview_complete() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE rows_count integer; blocking_count integer;
BEGIN
 SELECT count(*),count(*) FILTER(WHERE jsonb_array_length(snapshot->'source_issues')>0 OR jsonb_array_length(snapshot->'concerns')>0)
 INTO rows_count,blocking_count FROM pharmacy_catalogue_import_preview_rows WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND preview_id=NEW.id;
 IF rows_count<>(NEW.snapshot->>'row_count')::integer OR blocking_count<>(NEW.snapshot->>'blocking_row_count')::integer THEN
  RAISE EXCEPTION 'catalogue preview incomplete' USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER pharmacy_catalogue_preview_complete AFTER INSERT ON pharmacy_catalogue_import_previews DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_preview_complete();

DO $tables$ DECLARE target text;BEGIN
 FOREACH target IN ARRAY ARRAY['pharmacy_catalogue_import_previews','pharmacy_catalogue_import_preview_rows'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',target);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',target);
  EXECUTE format($policy$CREATE POLICY tenant_isolation ON %I USING(hms_tenant_visible(tenant_id) AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
   WITH CHECK(pharmacy_outlet_allowed(tenant_id,outlet_id,true) AND actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''))$policy$,target);
  EXECUTE format('CREATE TRIGGER %I AFTER INSERT ON %I FOR EACH ROW EXECUTE FUNCTION audit_record_change()',target||'_audit',target);
  EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE OR TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable()',target||'_immutable',target);
 END LOOP;
END $tables$;

DO $purpose$
DECLARE target text;
BEGIN
 FOREACH target IN ARRAY ARRAY['pharmacy_catalogue_import_previews','pharmacy_catalogue_import_preview_rows'] LOOP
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
