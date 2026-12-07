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

CREATE TABLE pharmacy_catalogue_import_validations (
 id uuid NOT NULL CHECK(substring(id::text,15,1)='7'),
 tenant_id uuid NOT NULL, outlet_id uuid NOT NULL, preview_id uuid NOT NULL,
 actor_subject text NOT NULL CHECK(length(btrim(actor_subject)) BETWEEN 1 AND 200),
 expected_version bigint NOT NULL CHECK(expected_version BETWEEN 0 AND 9007199254740990),
 version bigint NOT NULL CHECK(version=expected_version+1),
 preview_version bigint NOT NULL CHECK(preview_version BETWEEN 1 AND 9007199254740991),
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 CHECK(request_hash=encode(sha256(convert_to(format('{"preview_version":%s,"expected_version":%s}',preview_version,expected_version),'UTF8')),'hex')),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object' AND octet_length(snapshot::text)<=8192),
 created_at timestamptz NOT NULL,
 admission_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,outlet_id,id),
 UNIQUE(tenant_id,outlet_id,preview_id,version),
 FOREIGN KEY(tenant_id,outlet_id,preview_id) REFERENCES pharmacy_catalogue_import_previews(tenant_id,outlet_id,id) ON DELETE RESTRICT,
 CHECK(COALESCE(snapshot->>'id'=id::text AND snapshot->>'tenant_id'=tenant_id::text
  AND snapshot->>'outlet_id'=outlet_id::text AND snapshot->>'preview_id'=preview_id::text
  AND snapshot->>'actor_subject'=actor_subject AND (snapshot->>'version')::bigint=version
  AND snapshot->>'state'='prepared' AND (snapshot->>'created_at')::timestamptz=created_at
  AND snapshot->>'preview_sha256' ~ '^[a-f0-9]{64}$' AND snapshot->>'upload_sha256' ~ '^[a-f0-9]{64}$'
  AND (snapshot->>'row_count')::integer BETWEEN 0 AND 10000
  AND (snapshot->>'processed_row_count')::integer=0 AND (snapshot->>'matched_row_count')::integer=0
  AND (snapshot->>'review_row_count')::integer=0 AND (snapshot->>'rejected_row_count')::integer=0
  AND snapshot->'input'=jsonb_build_object('preview_version',preview_version,'expected_version',expected_version),false))
);
CREATE INDEX pharmacy_catalogue_validation_history ON pharmacy_catalogue_import_validations(tenant_id,outlet_id,preview_id,created_at DESC,id DESC);

CREATE FUNCTION pharmacy_catalogue_validation_admit()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE parent pharmacy_catalogue_import_previews; source pharmacy_catalogue_import_source_state; latest bigint;
BEGIN
 SELECT * INTO STRICT parent FROM pharmacy_catalogue_import_previews
 WHERE(tenant_id,outlet_id,id)=(NEW.tenant_id,NEW.outlet_id,NEW.preview_id);
 SELECT * INTO STRICT source FROM pharmacy_catalogue_import_source_state
 WHERE(tenant_id,outlet_id,batch_id)=(NEW.tenant_id,NEW.outlet_id,parent.batch_id) FOR UPDATE;
 SELECT COALESCE(max(version),0)INTO latest FROM pharmacy_catalogue_import_validations
 WHERE(tenant_id,outlet_id,preview_id)=(NEW.tenant_id,NEW.outlet_id,NEW.preview_id);
 IF NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_subject',true),'')
  OR NEW.actor_subject<>parent.actor_subject OR NEW.preview_version<>parent.preview_version
  OR NEW.expected_version<>latest OR NEW.admission_xid<>pg_current_xact_id()
  OR NEW.snapshot->>'batch_id' IS DISTINCT FROM parent.batch_id::text
  OR NEW.snapshot->>'preview_sha256' IS DISTINCT FROM encode(sha256(convert_to(parent.snapshot::text,'UTF8')),'hex')
  OR NEW.snapshot->>'upload_sha256' IS DISTINCT FROM parent.snapshot->>'source_sha256'
  OR NEW.snapshot->'row_count' IS DISTINCT FROM parent.snapshot->'row_count'
  OR source.source_status<>'available' OR source.source_version<>parent.source_version
  OR source.source_generation IS DISTINCT FROM parent.source_generation
  OR source.released_generation IS DISTINCT FROM parent.released_generation
  OR source.released_sha256 IS DISTINCT FROM parent.snapshot->>'source_sha256'
  OR parent.preview_version<>(SELECT max(preview_version)FROM pharmacy_catalogue_import_previews
    WHERE(tenant_id,outlet_id,batch_id)=(parent.tenant_id,parent.outlet_id,parent.batch_id)) THEN
  RAISE EXCEPTION 'invalid catalogue validation admission' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_validation_admit BEFORE INSERT ON pharmacy_catalogue_import_validations
 FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_validation_admit();
ALTER TABLE pharmacy_catalogue_import_validations ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_import_validations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_catalogue_import_validations
 USING(hms_tenant_visible(tenant_id)AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
 WITH CHECK(pharmacy_outlet_allowed(tenant_id,outlet_id,true));
CREATE POLICY validation_actor ON pharmacy_catalogue_import_validations AS RESTRICTIVE
 USING(actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''))
 WITH CHECK(actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''));
CREATE TRIGGER pharmacy_catalogue_validation_audit AFTER INSERT ON pharmacy_catalogue_import_validations
 FOR EACH ROW EXECUTE FUNCTION audit_record_change();
CREATE TRIGGER pharmacy_catalogue_validation_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON pharmacy_catalogue_import_validations
 FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();

CREATE FUNCTION pharmacy_catalogue_validation_proposals(tenant uuid,outlet uuid,preview uuid)RETURNS text LANGUAGE sql STABLE AS $$
 SELECT encode(sha256(convert_to(COALESCE(string_agg(r.id::text||':'||COALESCE(s.version,0)::text,',' ORDER BY r.source_row),''),'UTF8')),'hex')
 FROM pharmacy_catalogue_import_preview_rows r LEFT JOIN LATERAL(
  SELECT max(version) AS version FROM pharmacy_catalogue_import_selections s
  WHERE(s.tenant_id,s.outlet_id,s.row_id)=(r.tenant_id,r.outlet_id,r.id)
 )s ON true WHERE(r.tenant_id,r.outlet_id,r.preview_id)=(tenant,outlet,preview)
$$;

CREATE TABLE pharmacy_catalogue_import_validation_chunks(
 id uuid NOT NULL CHECK(substring(id::text,15,1)='7'),tenant_id uuid NOT NULL,outlet_id uuid NOT NULL,
 validation_id uuid NOT NULL,preview_id uuid NOT NULL,actor_subject text NOT NULL,
 start_offset integer NOT NULL CHECK(start_offset BETWEEN 0 AND 9999),
 row_count integer NOT NULL CHECK(row_count BETWEEN 1 AND 100),
 matched_row_count integer NOT NULL CHECK(matched_row_count>=0),
 review_row_count integer NOT NULL CHECK(review_row_count>=0),
 rejected_row_count integer NOT NULL CHECK(rejected_row_count>=0),
 CHECK(matched_row_count+review_row_count+rejected_row_count=row_count),
 request_hash text NOT NULL CHECK(request_hash=encode(sha256(convert_to(format('{"expected_offset":%s}',start_offset),'UTF8')),'hex')),
 proposal_sha256 text NOT NULL CHECK(proposal_sha256 ~ '^[a-f0-9]{64}$'),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object' AND octet_length(snapshot::text)<=4194304),
 created_at timestamptz NOT NULL,admission_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,outlet_id,id),UNIQUE(tenant_id,outlet_id,validation_id,start_offset),
 FOREIGN KEY(tenant_id,outlet_id,validation_id) REFERENCES pharmacy_catalogue_import_validations(tenant_id,outlet_id,id),
 CHECK(COALESCE(snapshot->>'id'=id::text AND snapshot->>'tenant_id'=tenant_id::text AND snapshot->>'outlet_id'=outlet_id::text
 AND snapshot->>'validation_id'=validation_id::text AND snapshot->>'preview_id'=preview_id::text AND snapshot->>'actor_subject'=actor_subject
 AND (snapshot->>'start_offset')::integer=start_offset AND (snapshot->>'next_offset')::integer=start_offset+row_count
 AND (snapshot->>'row_count')::integer=row_count AND (snapshot->>'matched_row_count')::integer=matched_row_count
 AND (snapshot->>'review_row_count')::integer=review_row_count AND (snapshot->>'rejected_row_count')::integer=rejected_row_count
 AND snapshot->'input'=jsonb_build_object('expected_offset',start_offset) AND snapshot->>'proposal_sha256'=proposal_sha256
 AND snapshot->>'validator_version'='catalogue-identity-v1' AND (snapshot->>'created_at')::timestamptz=created_at
 AND jsonb_typeof(snapshot->'rows')='array' AND jsonb_array_length(snapshot->'rows')=row_count
 AND snapshot->'source_snapshot'->>'sha256' ~ '^[a-f0-9]{64}$'
 AND (snapshot->'source_snapshot'->>'published_releases')::bigint BETWEEN 1 AND 9007199254740991
 AND (snapshot->'source_snapshot'->>'last_sequence')::bigint BETWEEN 1 AND 9007199254740991,false))
);
CREATE TABLE pharmacy_catalogue_import_validation_rows(
 id uuid NOT NULL,tenant_id uuid NOT NULL,outlet_id uuid NOT NULL,validation_id uuid NOT NULL,chunk_id uuid NOT NULL,
 preview_id uuid NOT NULL,actor_subject text NOT NULL,ordinal integer NOT NULL CHECK(ordinal BETWEEN 0 AND 9999),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object' AND octet_length(snapshot::text)<=40000),
 created_at timestamptz NOT NULL,admission_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 PRIMARY KEY(tenant_id,outlet_id,validation_id,id),UNIQUE(tenant_id,outlet_id,validation_id,ordinal),
 FOREIGN KEY(tenant_id,outlet_id,chunk_id) REFERENCES pharmacy_catalogue_import_validation_chunks(tenant_id,outlet_id,id),
 FOREIGN KEY(tenant_id,outlet_id,id) REFERENCES pharmacy_catalogue_import_preview_rows(tenant_id,outlet_id,id),
 CHECK(COALESCE(snapshot->>'row_id'=id::text AND snapshot->>'status'IN('matched','review_required','invalid')
 AND snapshot->>'match_method'IN('none','gtin','structured','proposal') AND snapshot->>'lookup_status'IN('queried','not_attempted')
 AND (snapshot->>'proposal_version')::bigint BETWEEN 0 AND 9007199254740991
 AND snapshot->>'row_sha256' ~ '^[a-f0-9]{64}$' AND jsonb_typeof(snapshot->'concerns')='array'
 AND jsonb_typeof(snapshot->'source_issues')='array' AND jsonb_typeof(snapshot->'candidate_version_ids')='array'
 AND jsonb_array_length(snapshot->'candidate_version_ids')<=20
 AND (snapshot->>'status'<>'matched'OR jsonb_typeof(snapshot->'source')='object'),false))
);
-- A hidden cursor coordinate encodes source order; this is not a business timestamp.
CREATE INDEX pharmacy_catalogue_validation_row_position ON pharmacy_catalogue_import_validation_rows
 (tenant_id,outlet_id,validation_id,((timestamp '2000-01-01'-ordinal*interval '1 microsecond')AT TIME ZONE 'UTC')DESC,id DESC);

CREATE FUNCTION pharmacy_catalogue_validation_chunk_admit()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE manifest pharmacy_catalogue_import_validations;parent pharmacy_catalogue_import_previews;
 source pharmacy_catalogue_import_source_state;processed integer;first jsonb;
BEGIN
 SELECT * INTO STRICT manifest FROM pharmacy_catalogue_import_validations
 WHERE(tenant_id,outlet_id,id)=(NEW.tenant_id,NEW.outlet_id,NEW.validation_id)FOR UPDATE;
 SELECT * INTO STRICT parent FROM pharmacy_catalogue_import_previews WHERE(tenant_id,outlet_id,id)=(NEW.tenant_id,NEW.outlet_id,manifest.preview_id);
 SELECT * INTO STRICT source FROM pharmacy_catalogue_import_source_state WHERE(tenant_id,outlet_id,batch_id)=(NEW.tenant_id,NEW.outlet_id,parent.batch_id)FOR UPDATE;
 SELECT COALESCE(sum(row_count),0)INTO processed FROM pharmacy_catalogue_import_validation_chunks WHERE(tenant_id,outlet_id,validation_id)=(NEW.tenant_id,NEW.outlet_id,manifest.id);
 SELECT snapshot INTO first FROM pharmacy_catalogue_import_validation_chunks WHERE(tenant_id,outlet_id,validation_id)=(NEW.tenant_id,NEW.outlet_id,manifest.id)ORDER BY start_offset LIMIT 1;
 IF NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_subject',true),'')OR NEW.actor_subject<>manifest.actor_subject
 OR NEW.preview_id<>parent.id OR NEW.admission_xid<>pg_current_xact_id()OR NEW.start_offset<>processed
 OR NEW.row_count<>LEAST(100,(manifest.snapshot->>'row_count')::integer-processed)
 OR NEW.proposal_sha256 IS DISTINCT FROM pharmacy_catalogue_validation_proposals(NEW.tenant_id,NEW.outlet_id,NEW.preview_id)
 OR NEW.snapshot->>'batch_id' IS DISTINCT FROM parent.batch_id::text
 OR NEW.snapshot->'source_snapshot'IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_catalogue_source_snapshot',true),'')::jsonb
 OR(first IS NOT NULL AND(first->'source_snapshot'IS DISTINCT FROM NEW.snapshot->'source_snapshot'
  OR first->>'proposal_sha256'IS DISTINCT FROM NEW.proposal_sha256 OR first->>'validator_version'IS DISTINCT FROM NEW.snapshot->>'validator_version'))
 OR source.source_status<>'available' OR source.source_version<>parent.source_version
 OR source.source_generation IS DISTINCT FROM parent.source_generation OR source.released_generation IS DISTINCT FROM parent.released_generation
 OR source.released_sha256 IS DISTINCT FROM parent.snapshot->>'source_sha256'
 OR parent.preview_version<>(SELECT max(preview_version)FROM pharmacy_catalogue_import_previews WHERE(tenant_id,outlet_id,batch_id)=(parent.tenant_id,parent.outlet_id,parent.batch_id))
 OR manifest.version<>(SELECT max(version)FROM pharmacy_catalogue_import_validations WHERE(tenant_id,outlet_id,preview_id)=(manifest.tenant_id,manifest.outlet_id,manifest.preview_id))THEN
 RAISE EXCEPTION 'invalid validation chunk admission' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_validation_chunk_admit BEFORE INSERT ON pharmacy_catalogue_import_validation_chunks FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_validation_chunk_admit();

CREATE FUNCTION pharmacy_catalogue_validation_row_admit()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE parent pharmacy_catalogue_import_validation_chunks;raw pharmacy_catalogue_import_preview_rows;
BEGIN
 SELECT * INTO STRICT parent FROM pharmacy_catalogue_import_validation_chunks WHERE(tenant_id,outlet_id,id)=(NEW.tenant_id,NEW.outlet_id,NEW.chunk_id);
 SELECT * INTO STRICT raw FROM pharmacy_catalogue_import_preview_rows WHERE(tenant_id,outlet_id,preview_id,id)=(NEW.tenant_id,NEW.outlet_id,NEW.preview_id,NEW.id);
 IF NEW.actor_subject IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_subject',true),'')OR NEW.actor_subject<>parent.actor_subject
 OR NEW.validation_id<>parent.validation_id OR NEW.preview_id<>parent.preview_id OR NEW.admission_xid<>parent.admission_xid OR NEW.admission_xid<>pg_current_xact_id()
 OR NEW.created_at<>parent.created_at OR NEW.ordinal<parent.start_offset OR NEW.ordinal>=parent.start_offset+parent.row_count
 OR NEW.snapshot->>'row_sha256' IS DISTINCT FROM encode(sha256(convert_to(raw.snapshot::text,'UTF8')),'hex')
 OR NEW.snapshot->'source_row' IS DISTINCT FROM raw.snapshot->'source_row' THEN
 RAISE EXCEPTION 'invalid validation row admission' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_validation_row_admit BEFORE INSERT ON pharmacy_catalogue_import_validation_rows FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_validation_row_admit();

CREATE FUNCTION pharmacy_catalogue_validation_chunk_complete()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE n integer;matched integer;held integer;invalid integer;rows jsonb;
BEGIN
 SELECT count(*),count(*)FILTER(WHERE snapshot->>'status'='matched'),count(*)FILTER(WHERE snapshot->>'status'='review_required'),
 count(*)FILTER(WHERE snapshot->>'status'='invalid'),jsonb_agg(snapshot ORDER BY ordinal)
 INTO n,matched,held,invalid,rows FROM pharmacy_catalogue_import_validation_rows WHERE(tenant_id,outlet_id,chunk_id)=(NEW.tenant_id,NEW.outlet_id,NEW.id);
 IF n<>NEW.row_count OR matched<>NEW.matched_row_count OR held<>NEW.review_row_count OR invalid<>NEW.rejected_row_count
 OR rows IS DISTINCT FROM NEW.snapshot->'rows' OR EXISTS(
 SELECT 1 FROM(SELECT id,row_number()OVER(ORDER BY source_row)-1 AS ordinal FROM pharmacy_catalogue_import_preview_rows
 WHERE(tenant_id,outlet_id,preview_id)=(NEW.tenant_id,NEW.outlet_id,NEW.preview_id))raw
 LEFT JOIN pharmacy_catalogue_import_validation_rows r ON(r.tenant_id,r.outlet_id,r.chunk_id,r.id)=(NEW.tenant_id,NEW.outlet_id,NEW.id,raw.id)
 WHERE raw.ordinal>=NEW.start_offset AND raw.ordinal<NEW.start_offset+NEW.row_count AND r.ordinal IS DISTINCT FROM raw.ordinal)THEN
 RAISE EXCEPTION 'incomplete validation chunk' USING ERRCODE='23514';END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER pharmacy_catalogue_validation_chunk_complete AFTER INSERT ON pharmacy_catalogue_import_validation_chunks DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_validation_chunk_complete();
CREATE TRIGGER pharmacy_catalogue_validation_chunk_audit AFTER INSERT ON pharmacy_catalogue_import_validation_chunks FOR EACH ROW EXECUTE FUNCTION audit_record_change();
DO $rows$DECLARE target text;BEGIN
 FOREACH target IN ARRAY ARRAY['pharmacy_catalogue_import_validation_chunks','pharmacy_catalogue_import_validation_rows']LOOP
 EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',target);EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',target);
 EXECUTE format('CREATE POLICY tenant_isolation ON %I USING(hms_tenant_visible(tenant_id)AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))WITH CHECK(pharmacy_outlet_allowed(tenant_id,outlet_id,true))',target);
 EXECUTE format($p$CREATE POLICY validation_actor ON %I AS RESTRICTIVE USING(actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''))WITH CHECK(actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''))$p$,target);
 EXECUTE format('CREATE TRIGGER pharmacy_validation_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable()',target);
 END LOOP;
END $rows$;

DO $purpose$
DECLARE target text;
BEGIN
 FOREACH target IN ARRAY ARRAY['pharmacy_catalogue_import_validations','pharmacy_catalogue_import_validation_chunks','pharmacy_catalogue_import_validation_rows'] LOOP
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
