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

CREATE TABLE pharmacy_catalogue_import_batches (
 id uuid NOT NULL CHECK(substring(id::text,15,1)='7'),
 tenant_id uuid NOT NULL,
 outlet_id uuid NOT NULL,
 file_id uuid NOT NULL CHECK(substring(file_id::text,15,1)='7'),
 filename text NOT NULL CHECK(length(filename) BETWEEN 1 AND 180 AND filename !~ '[[:cntrl:]/\\]'),
 content_type text NOT NULL CHECK(content_type IN('text/csv','application/vnd.openxmlformats-officedocument.spreadsheetml.sheet')),
 size bigint NOT NULL CHECK(size BETWEEN 1 AND 5242880),
 sha256 text NOT NULL CHECK(sha256 ~ '^[a-f0-9]{64}$'),
 actor_subject text NOT NULL CHECK(length(btrim(actor_subject)) BETWEEN 1 AND 200),
 request_hash text NOT NULL CHECK(request_hash ~ '^[a-f0-9]{64}$'),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,outlet_id,id),
 CONSTRAINT pharmacy_catalogue_import_source_file UNIQUE(tenant_id,outlet_id,file_id),
 FOREIGN KEY(tenant_id,outlet_id) REFERENCES pharmacy_outlets(tenant_id,id),
 CHECK(COALESCE(snapshot->>'id'=id::text AND snapshot->>'outlet_id'=outlet_id::text
  AND snapshot->>'file_id'=file_id::text AND snapshot->>'filename'=filename
  AND snapshot->>'content_type'=content_type AND (snapshot->>'size')::bigint=size
  AND snapshot->>'sha256'=sha256 AND snapshot->>'actor_subject'=actor_subject
  AND snapshot->>'source_status'='upload_pending' AND (snapshot->>'scan_attempt')::bigint=1
  AND (snapshot->>'created_at')::timestamptz=created_at AND (snapshot->>'updated_at')::timestamptz=created_at
  AND snapshot->'uploaded_at'='null'::jsonb AND snapshot->'scanned_at'='null'::jsonb AND snapshot->'failure_code'='null'::jsonb AND(snapshot->>'source_version')::bigint=1 AND snapshot->'sheet_names'='null'::jsonb,false))
);
ALTER TABLE pharmacy_catalogue_import_batches ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_import_batches FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_catalogue_import_batches
 USING(hms_tenant_visible(tenant_id) AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
 WITH CHECK(pharmacy_outlet_allowed(tenant_id,outlet_id,true) AND actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''));
CREATE INDEX pharmacy_catalogue_import_batch_history ON pharmacy_catalogue_import_batches(tenant_id,outlet_id,created_at DESC,id DESC);
CREATE TRIGGER pharmacy_catalogue_import_batch_audit AFTER INSERT ON pharmacy_catalogue_import_batches
 FOR EACH ROW EXECUTE FUNCTION audit_record_change();
CREATE TRIGGER pharmacy_catalogue_import_batch_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON pharmacy_catalogue_import_batches
 FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();

CREATE UNIQUE INDEX pharmacy_catalogue_import_batch_file ON pharmacy_catalogue_import_batches(tenant_id,outlet_id,id,file_id);

CREATE FUNCTION pharmacy_catalogue_source_sheets_valid(names jsonb) RETURNS boolean LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE item jsonb;
BEGIN
 IF jsonb_typeof(names)<>'array' OR jsonb_array_length(names)>16 THEN RETURN false;END IF;
 FOR item IN SELECT value FROM jsonb_array_elements(names) LOOP
  IF jsonb_typeof(item)<>'string' OR length(item#>>'{}') NOT BETWEEN 1 AND 256 OR (item#>>'{}') ~ '[[:cntrl:]]' THEN RETURN false;END IF;
 END LOOP;
 RETURN true;
END $$;

CREATE TABLE pharmacy_catalogue_import_source_state(
 tenant_id uuid NOT NULL,outlet_id uuid NOT NULL,batch_id uuid NOT NULL,file_id uuid NOT NULL,
 id uuid GENERATED ALWAYS AS(batch_id) STORED,
 source_version bigint NOT NULL DEFAULT 1 CHECK(source_version BETWEEN 1 AND 9007199254740991),
 source_status text NOT NULL DEFAULT 'upload_pending' CHECK(source_status IN('upload_pending','scan_pending','available','rejected','scan_error')),
 scan_attempt bigint NOT NULL DEFAULT 1 CHECK(scan_attempt BETWEEN 1 AND 9007199254740991),
 scan_requested_by text NOT NULL CHECK(length(btrim(scan_requested_by)) BETWEEN 1 AND 200),
 upload_started_at timestamptz,uploaded_at timestamptz,source_generation bigint CHECK(source_generation>0),
 source_inspector_version text CHECK(source_inspector_version ~ '^[a-z0-9._-]{1,80}$'),
 sheet_names jsonb NOT NULL DEFAULT '[]' CHECK(pharmacy_catalogue_source_sheets_valid(sheet_names)),
 released_generation bigint CHECK(released_generation>0),released_sha256 text CHECK(released_sha256 ~ '^[a-f0-9]{64}$'),
 engine_version text CHECK(length(engine_version) BETWEEN 1 AND 128),definition_version text CHECK(length(definition_version) BETWEEN 1 AND 128),definitions_updated_at timestamptz,scanned_at timestamptz,
 failure_code text CHECK(failure_code IN('unsupported_content','malware_detected','scanner_unavailable','storage_unavailable','integrity_mismatch')),
 created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,outlet_id,batch_id),
 FOREIGN KEY(tenant_id,outlet_id,batch_id,file_id) REFERENCES pharmacy_catalogue_import_batches(tenant_id,outlet_id,id,file_id),
 CHECK((source_status='upload_pending' AND source_generation IS NULL AND uploaded_at IS NULL AND source_inspector_version IS NULL)
  OR(source_status<>'upload_pending' AND source_generation IS NOT NULL AND uploaded_at IS NOT NULL AND upload_started_at IS NOT NULL AND source_inspector_version IS NOT NULL)),
 CHECK(source_status NOT IN('scan_error','rejected') OR failure_code IS NOT NULL),
 CHECK(source_status<>'available' OR(released_generation IS NOT NULL AND released_sha256 IS NOT NULL AND engine_version IS NOT NULL AND definition_version IS NOT NULL AND definitions_updated_at IS NOT NULL AND scanned_at IS NOT NULL AND failure_code IS NULL)),
 CHECK(source_status='available' OR(released_generation IS NULL AND released_sha256 IS NULL)),
 CHECK(source_status NOT IN('upload_pending','scan_pending') OR failure_code IS NULL)
);
ALTER TABLE pharmacy_catalogue_import_source_state ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_import_source_state FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_catalogue_import_source_state
 USING(hms_tenant_visible(tenant_id) AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
 WITH CHECK(pharmacy_outlet_allowed(tenant_id,outlet_id,true));

CREATE FUNCTION pharmacy_catalogue_source_state_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE origin pharmacy_catalogue_import_batches%ROWTYPE;
BEGIN
 SELECT * INTO origin FROM pharmacy_catalogue_import_batches WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND id=NEW.batch_id AND file_id=NEW.file_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'source intent unavailable' USING ERRCODE='23514';END IF;
 IF TG_OP='INSERT' THEN
  IF NEW.source_version<>1 OR NEW.source_status<>'upload_pending' OR NEW.scan_attempt<>1 OR NEW.scan_requested_by<>origin.actor_subject OR NEW.scan_requested_by IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_subject',true),'') OR NEW.upload_started_at IS NOT NULL OR NEW.created_at<>origin.created_at OR NEW.updated_at<>origin.created_at THEN RAISE EXCEPTION 'invalid initial source state' USING ERRCODE='23514';END IF;
  RETURN NEW;
 END IF;
 IF NEW.tenant_id<>OLD.tenant_id OR NEW.outlet_id<>OLD.outlet_id OR NEW.batch_id<>OLD.batch_id OR NEW.file_id<>OLD.file_id OR NEW.created_at<>OLD.created_at THEN RAISE EXCEPTION 'immutable source binding' USING ERRCODE='23514';END IF;
 IF OLD.source_generation IS NOT NULL AND(NEW.source_generation IS DISTINCT FROM OLD.source_generation OR NEW.uploaded_at IS DISTINCT FROM OLD.uploaded_at OR NEW.source_inspector_version IS DISTINCT FROM OLD.source_inspector_version OR NEW.sheet_names IS DISTINCT FROM OLD.sheet_names) THEN RAISE EXCEPTION 'immutable source upload' USING ERRCODE='23514';END IF;
 IF OLD.upload_started_at IS NOT NULL AND NEW.upload_started_at IS DISTINCT FROM OLD.upload_started_at THEN RAISE EXCEPTION 'immutable upload start' USING ERRCODE='23514';END IF;
 IF current_user='helivanta_pharmacy_evidence_worker' THEN
  IF pharmacy_catalogue_source_attempt_open(OLD.tenant_id,OLD.outlet_id,OLD.batch_id,OLD.file_id,OLD.scan_attempt) IS DISTINCT FROM true THEN RAISE EXCEPTION 'source attempt expired or unavailable' USING ERRCODE='23514';END IF;
  IF NEW.scan_attempt<>OLD.scan_attempt OR NEW.scan_requested_by<>OLD.scan_requested_by OR NEW.upload_started_at IS DISTINCT FROM OLD.upload_started_at OR NEW.source_generation IS DISTINCT FROM OLD.source_generation OR NEW.source_status NOT IN('available','rejected','scan_error','scan_pending') OR OLD.source_status NOT IN('scan_pending','scan_error') THEN RAISE EXCEPTION 'invalid source worker transition' USING ERRCODE='23514';END IF;
 ELSE
  IF NEW.source_status='upload_pending' THEN
   IF OLD.source_status<>'upload_pending' OR NEW.scan_requested_by<>OLD.scan_requested_by OR NEW.scan_attempt<>OLD.scan_attempt THEN RAISE EXCEPTION 'invalid source upload attempt' USING ERRCODE='23514';END IF;
  ELSIF NEW.source_status='scan_pending' THEN
   IF NOT(OLD.source_status='upload_pending' AND NEW.scan_attempt=1 OR (OLD.source_status='scan_error' OR OLD.source_status='scan_pending' AND pharmacy_catalogue_source_attempt_open(OLD.tenant_id,OLD.outlet_id,OLD.batch_id,OLD.file_id,OLD.scan_attempt) IS FALSE) AND NEW.scan_attempt=OLD.scan_attempt+1) OR NEW.scan_requested_by IS DISTINCT FROM NULLIF(current_setting('app.pharmacy_subject',true),'') THEN RAISE EXCEPTION 'invalid source scan admission' USING ERRCODE='23514';END IF;
  ELSE RAISE EXCEPTION 'source verdict requires worker' USING ERRCODE='23514';END IF;
  IF NEW.scanned_at IS NOT NULL OR NEW.engine_version IS NOT NULL OR NEW.definition_version IS NOT NULL OR NEW.definitions_updated_at IS NOT NULL OR NEW.failure_code IS NOT NULL THEN RAISE EXCEPTION 'source verdict requires worker' USING ERRCODE='23514';END IF;
 END IF;
 IF NEW.source_status='available' AND NEW.released_sha256 IS DISTINCT FROM origin.sha256 THEN RAISE EXCEPTION 'source checksum mismatch' USING ERRCODE='23514';END IF;
 NEW.source_version:=OLD.source_version+1;NEW.updated_at:=clock_timestamp();
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_source_guard BEFORE INSERT OR UPDATE ON pharmacy_catalogue_import_source_state FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_source_state_guard();
CREATE TRIGGER pharmacy_catalogue_source_immutable BEFORE DELETE OR TRUNCATE ON pharmacy_catalogue_import_source_state FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();
CREATE TRIGGER pharmacy_catalogue_source_audit AFTER INSERT OR UPDATE ON pharmacy_catalogue_import_source_state FOR EACH ROW EXECUTE FUNCTION audit_record_change();

CREATE TABLE pharmacy_catalogue_import_source_history(
 tenant_id uuid NOT NULL,outlet_id uuid NOT NULL,batch_id uuid NOT NULL,
 source_version bigint NOT NULL CHECK(source_version BETWEEN 1 AND 9007199254740991),
 actor_subject text NOT NULL CHECK(length(btrim(actor_subject)) BETWEEN 1 AND 200),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,outlet_id,batch_id,source_version),
 FOREIGN KEY(tenant_id,outlet_id,batch_id) REFERENCES pharmacy_catalogue_import_batches(tenant_id,outlet_id,id)
);
ALTER TABLE pharmacy_catalogue_import_source_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_import_source_history FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_catalogue_import_source_history
 USING(hms_tenant_visible(tenant_id) AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
 WITH CHECK(pharmacy_outlet_allowed(tenant_id,outlet_id,true) AND actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''));
CREATE FUNCTION pharmacy_catalogue_source_history_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE current_state pharmacy_catalogue_import_source_state%ROWTYPE;
BEGIN
 SELECT * INTO current_state FROM pharmacy_catalogue_import_source_state WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND batch_id=NEW.batch_id AND source_version=NEW.source_version;
 IF NOT FOUND OR NEW.snapshot IS DISTINCT FROM to_jsonb(current_state) THEN RAISE EXCEPTION 'invalid source history' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_source_history_guard BEFORE INSERT ON pharmacy_catalogue_import_source_history FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_source_history_guard();
CREATE TRIGGER pharmacy_catalogue_source_history_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON pharmacy_catalogue_import_source_history FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();
CREATE FUNCTION pharmacy_catalogue_source_history_append() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO pharmacy_catalogue_import_source_history(tenant_id,outlet_id,batch_id,source_version,actor_subject,snapshot)
 VALUES(NEW.tenant_id,NEW.outlet_id,NEW.batch_id,NEW.source_version,CASE WHEN current_user='helivanta_pharmacy_evidence_worker' THEN 'service:pharmacy-evidence-worker' ELSE NULLIF(current_setting('app.pharmacy_subject',true),'') END,to_jsonb(NEW));
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_source_history AFTER INSERT OR UPDATE ON pharmacy_catalogue_import_source_state FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_source_history_append();

CREATE TABLE pharmacy_catalogue_import_scan_admissions(
 tenant_id uuid NOT NULL,outlet_id uuid NOT NULL,batch_id uuid NOT NULL,file_id uuid NOT NULL,
 id uuid GENERATED ALWAYS AS(batch_id) STORED,
 scan_attempt bigint NOT NULL CHECK(scan_attempt BETWEEN 1 AND 9007199254740991),
 actor_subject text NOT NULL CHECK(length(btrim(actor_subject)) BETWEEN 1 AND 200),
 source_generation bigint NOT NULL CHECK(source_generation>0),snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),
 created_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,outlet_id,batch_id,scan_attempt),
 FOREIGN KEY(tenant_id,outlet_id,batch_id,file_id) REFERENCES pharmacy_catalogue_import_batches(tenant_id,outlet_id,id,file_id)
);
ALTER TABLE pharmacy_catalogue_import_scan_admissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_import_scan_admissions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_catalogue_import_scan_admissions
 USING(hms_tenant_visible(tenant_id) AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
 WITH CHECK(pharmacy_outlet_allowed(tenant_id,outlet_id,true) AND actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''));
CREATE FUNCTION pharmacy_catalogue_source_admission_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE origin pharmacy_catalogue_import_batches%ROWTYPE;state pharmacy_catalogue_import_source_state%ROWTYPE;
BEGIN
 SELECT * INTO origin FROM pharmacy_catalogue_import_batches WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND id=NEW.batch_id AND file_id=NEW.file_id;
 IF NOT FOUND THEN RAISE EXCEPTION 'source intent unavailable' USING ERRCODE='23514';END IF;
 SELECT * INTO state FROM pharmacy_catalogue_import_source_state WHERE tenant_id=NEW.tenant_id AND outlet_id=NEW.outlet_id AND batch_id=NEW.batch_id AND scan_attempt=NEW.scan_attempt AND source_status='scan_pending' AND source_generation=NEW.source_generation AND scan_requested_by=NEW.actor_subject;
 IF NOT FOUND OR NOT COALESCE(NEW.snapshot->>'id'=origin.id::text AND NEW.snapshot->>'file_id'=origin.file_id::text AND NEW.snapshot->>'outlet_id'=origin.outlet_id::text AND NEW.snapshot->>'sha256'=origin.sha256 AND NEW.snapshot->>'filename'=origin.filename AND NEW.snapshot->>'content_type'=origin.content_type AND(NEW.snapshot->>'size')::bigint=origin.size AND NEW.snapshot->>'actor_subject'=origin.actor_subject AND NEW.snapshot->>'source_status'='scan_pending' AND(NEW.snapshot->>'scan_attempt')::bigint=state.scan_attempt AND(NEW.snapshot->>'source_version')::bigint=state.source_version AND(NEW.snapshot->>'uploaded_at')::timestamptz=state.uploaded_at AND(NEW.snapshot->>'created_at')::timestamptz=origin.created_at AND(NEW.snapshot->>'updated_at')::timestamptz=state.updated_at AND NEW.created_at=state.updated_at AND NEW.snapshot->'sheet_names'='null'::jsonb AND NEW.snapshot->'scanned_at'='null'::jsonb AND NEW.snapshot->'failure_code'='null'::jsonb,false) THEN RAISE EXCEPTION 'invalid scan admission' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER pharmacy_catalogue_source_admission_guard BEFORE INSERT ON pharmacy_catalogue_import_scan_admissions FOR EACH ROW EXECUTE FUNCTION pharmacy_catalogue_source_admission_guard();
CREATE TRIGGER pharmacy_catalogue_source_admission_audit AFTER INSERT ON pharmacy_catalogue_import_scan_admissions FOR EACH ROW EXECUTE FUNCTION audit_record_change();
CREATE TRIGGER pharmacy_catalogue_source_admission_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON pharmacy_catalogue_import_scan_admissions FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();

CREATE FUNCTION pharmacy_catalogue_source_attempt_open(t uuid,o uuid,b uuid,f uuid,a bigint) RETURNS boolean LANGUAGE sql VOLATILE AS $$
 SELECT created_at+interval '45 minutes'>clock_timestamp()
 FROM pharmacy_catalogue_import_scan_admissions
 WHERE tenant_id=t AND outlet_id=o AND batch_id=b AND file_id=f AND scan_attempt=a
$$;

CREATE FUNCTION pharmacy_catalogue_source_worker_allowed(t uuid,o uuid,b uuid,f uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT current_user='helivanta_pharmacy_evidence_worker'
 AND COALESCE(current_setting('app.pharmacy_catalogue_source',true),'')='true'
 AND t::text=COALESCE(current_setting('app.tenant_id',true),'')
 AND o::text=COALESCE(current_setting('app.pharmacy_outlet',true),'')
 AND b::text=COALESCE(current_setting('app.pharmacy_catalogue_batch',true),'')
 AND f::text=COALESCE(current_setting('app.pharmacy_file',true),'')
 AND COALESCE(current_setting('app.pharmacy_licence',true),'')=''
 AND COALESCE(current_setting('app.pharmacy_prescription',true),'')=''
$$;
ALTER POLICY tenant_isolation ON pharmacy_catalogue_import_batches
 USING(hms_tenant_visible(tenant_id) AND CASE WHEN current_user='helivanta_pharmacy_evidence_worker' THEN pharmacy_catalogue_source_worker_allowed(tenant_id,outlet_id,id,file_id) ELSE pharmacy_outlet_allowed(tenant_id,outlet_id,false) END)
 WITH CHECK(current_user<>'helivanta_pharmacy_evidence_worker' AND pharmacy_outlet_allowed(tenant_id,outlet_id,true) AND actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),''));
ALTER POLICY tenant_isolation ON pharmacy_catalogue_import_source_state
 USING(hms_tenant_visible(tenant_id) AND CASE WHEN current_user='helivanta_pharmacy_evidence_worker' THEN pharmacy_catalogue_source_worker_allowed(tenant_id,outlet_id,batch_id,file_id) ELSE pharmacy_outlet_allowed(tenant_id,outlet_id,false) END)
 WITH CHECK(CASE WHEN current_user='helivanta_pharmacy_evidence_worker' THEN pharmacy_catalogue_source_worker_allowed(tenant_id,outlet_id,batch_id,file_id) AND scan_attempt::text=current_setting('app.pharmacy_scan_attempt',true) ELSE pharmacy_outlet_allowed(tenant_id,outlet_id,true) END);
ALTER POLICY tenant_isolation ON pharmacy_catalogue_import_scan_admissions
 USING(hms_tenant_visible(tenant_id) AND CASE WHEN current_user='helivanta_pharmacy_evidence_worker' THEN pharmacy_catalogue_source_worker_allowed(tenant_id,outlet_id,batch_id,file_id) AND scan_attempt::text=current_setting('app.pharmacy_scan_attempt',true) ELSE pharmacy_outlet_allowed(tenant_id,outlet_id,false) END);
ALTER POLICY tenant_isolation ON pharmacy_catalogue_import_source_history
 WITH CHECK(CASE WHEN current_user='helivanta_pharmacy_evidence_worker' THEN pharmacy_catalogue_source_worker_allowed(tenant_id,outlet_id,batch_id,(snapshot->>'file_id')::uuid) AND snapshot->>'scan_attempt'=current_setting('app.pharmacy_scan_attempt',true) AND actor_subject='service:pharmacy-evidence-worker' ELSE pharmacy_outlet_allowed(tenant_id,outlet_id,true) AND actor_subject=NULLIF(current_setting('app.pharmacy_subject',true),'') END);
GRANT SELECT ON pharmacy_catalogue_import_batches,pharmacy_catalogue_import_source_state,pharmacy_catalogue_import_scan_admissions TO helivanta_pharmacy_evidence_worker;
GRANT UPDATE(source_status,source_version,released_generation,released_sha256,engine_version,definition_version,definitions_updated_at,scanned_at,failure_code,updated_at) ON pharmacy_catalogue_import_source_state TO helivanta_pharmacy_evidence_worker;
GRANT INSERT ON pharmacy_catalogue_import_source_history TO helivanta_pharmacy_evidence_worker;

CREATE FUNCTION pharmacy_catalogue_source_audit_allowed(t uuid,actor text,kind text,rid uuid,operation text,fields text[],at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT COALESCE(pharmacy_catalogue_source_worker_allowed(t,NULLIF(current_setting('app.pharmacy_outlet',true),'')::uuid,rid,NULLIF(current_setting('app.pharmacy_file',true),'')::uuid)
 AND actor='service:pharmacy-evidence-worker' AND kind='pharmacy_catalogue_import_source_state' AND operation='update'
 AND cardinality(fields) BETWEEN 1 AND 10 AND fields<@ARRAY['source_status','source_version','released_generation','released_sha256','engine_version','definition_version','definitions_updated_at','scanned_at','failure_code','updated_at']::text[]
 AND at_time BETWEEN clock_timestamp()-interval '5 minutes' AND clock_timestamp()+interval '5 minutes',false)
$$;
CREATE FUNCTION pharmacy_catalogue_source_outbox_allowed(t uuid,event_id uuid,topic text,envelope jsonb,at_time timestamptz) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT COALESCE(t=NULLIF(current_setting('app.tenant_id',true),'')::uuid AND topic='helivanta.in.pharmacy.catalogue_source_changed.v1'
 AND jsonb_typeof(envelope)='object' AND envelope-ARRAY['event_id','type','version','occurred_at','tenant_id','data']='{}'::jsonb
 AND envelope->>'event_id'=event_id::text AND envelope->>'type'=topic AND envelope->'version'='1'::jsonb AND envelope->>'tenant_id'=t::text
 AND jsonb_typeof(envelope->'occurred_at')='string' AND length(envelope->>'occurred_at') BETWEEN 20 AND 35
 AND(envelope->>'occurred_at')::timestamptz BETWEEN at_time-interval '5 minutes' AND at_time+interval '5 minutes'
 AND EXISTS(SELECT 1 FROM pharmacy_catalogue_import_source_state s
  WHERE pharmacy_catalogue_source_worker_allowed(s.tenant_id,s.outlet_id,s.batch_id,s.file_id)
  AND s.tenant_id=t AND s.scan_attempt::text=current_setting('app.pharmacy_scan_attempt',true) AND s.source_status IN('available','rejected','scan_error')
  AND envelope->'data'=jsonb_build_object('outlet_id',s.outlet_id::text,'batch_id',s.batch_id::text,'file_id',s.file_id::text,'scan_attempt',s.scan_attempt,'source_version',s.source_version,'status',s.source_status)),false)
$$;
DO $worker_boundaries$
DECLARE previous text;
BEGIN
 SELECT pg_get_expr(p.polwithcheck,p.polrelid) INTO previous FROM pg_policy p WHERE p.polrelid='audit_events'::regclass AND p.polname='pharmacy_worker_audit_boundary';
 IF previous IS NULL THEN RAISE EXCEPTION 'pharmacy worker audit boundary unavailable' USING ERRCODE='23514';END IF;
 EXECUTE format('ALTER POLICY pharmacy_worker_audit_boundary ON audit_events WITH CHECK((%s) OR pharmacy_catalogue_source_audit_allowed(tenant_id,actor_subject,resource_type,resource_id,action,changed_fields,occurred_at))',previous);
 SELECT pg_get_expr(p.polwithcheck,p.polrelid) INTO previous FROM pg_policy p WHERE p.polrelid='outbox_events'::regclass AND p.polname='pharmacy_worker_outbox_boundary';
 IF previous IS NULL THEN RAISE EXCEPTION 'pharmacy worker outbox boundary unavailable' USING ERRCODE='23514';END IF;
 EXECUTE format('ALTER POLICY pharmacy_worker_outbox_boundary ON outbox_events WITH CHECK((%s) OR pharmacy_catalogue_source_outbox_allowed(tenant_id,id,subject,payload,created_at))',previous);
END $worker_boundaries$;

DO $purpose$
DECLARE target text;
BEGIN
 FOREACH target IN ARRAY ARRAY['pharmacy_catalogue_import_batches','pharmacy_catalogue_import_source_state','pharmacy_catalogue_import_source_history','pharmacy_catalogue_import_scan_admissions'] LOOP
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
