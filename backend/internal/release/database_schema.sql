CREATE TABLE public.release_policy_changes (
 environment text NOT NULL CHECK(environment IN ('development','production')),
 command_id uuid NOT NULL,
 expected_version bigint NOT NULL CHECK(expected_version>=0),
 version bigint NOT NULL CHECK(version=expected_version+1),
 actor text NOT NULL CHECK(length(actor) BETWEEN 1 AND 200),
 reason text NOT NULL CHECK(length(reason) BETWEEN 1 AND 500),
 before_document jsonb NOT NULL,
 after_document jsonb NOT NULL,
 committed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(environment,command_id), UNIQUE(environment,version)
);
CREATE TABLE public.release_policy_state (
 environment text PRIMARY KEY CHECK(environment IN ('development','production')),
 version bigint NOT NULL CHECK(version>=1),
 document jsonb NOT NULL CHECK(jsonb_typeof(document)='object' AND pg_column_size(document)<=262144),
 command_id uuid NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(environment,command_id) REFERENCES public.release_policy_changes(environment,command_id)
);
ALTER TABLE public.release_policy_changes ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.release_policy_changes FORCE ROW LEVEL SECURITY;
ALTER TABLE public.release_policy_state ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.release_policy_state FORCE ROW LEVEL SECURITY;
CREATE POLICY release_policy_owner ON public.release_policy_state TO helivanta USING(true) WITH CHECK(true);
CREATE POLICY release_policy_reader ON public.release_policy_state FOR SELECT TO hms_app USING(true);
CREATE POLICY release_changes_read ON public.release_policy_changes FOR SELECT TO helivanta USING(true);
CREATE POLICY release_changes_append ON public.release_policy_changes FOR INSERT TO helivanta WITH CHECK(true);
REVOKE ALL ON public.release_policy_changes,public.release_policy_state FROM PUBLIC,hms_app;
GRANT SELECT ON public.release_policy_state TO hms_app;
INSERT INTO public.release_policy_changes(environment,command_id,expected_version,version,actor,reason,before_document,after_document)
 VALUES('development','00000000-0000-7000-8000-000000000001',0,1,'schema-initialization','Initialize disabled development policy','{"values":{}}','{"values":{}}');
INSERT INTO public.release_policy_state(environment,version,document,command_id)
 VALUES('development',1,'{"values":{}}','00000000-0000-7000-8000-000000000001');
CREATE FUNCTION public.release_policy_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'release policy history cannot be changed or removed' USING ERRCODE='42501'; END $$;
CREATE TRIGGER release_changes_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON public.release_policy_changes
 FOR EACH STATEMENT EXECUTE FUNCTION public.release_policy_immutable();
CREATE TRIGGER release_state_retained BEFORE DELETE OR TRUNCATE ON public.release_policy_state
 FOR EACH STATEMENT EXECUTE FUNCTION public.release_policy_immutable();
CREATE FUNCTION public.release_policy_receipt_required() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.environment<>OLD.environment OR NEW.version<>OLD.version+1 OR NOT EXISTS(
  SELECT 1 FROM public.release_policy_changes c WHERE c.environment=OLD.environment AND c.command_id=NEW.command_id
   AND c.expected_version=OLD.version AND c.version=NEW.version
   AND c.before_document=OLD.document AND c.after_document=NEW.document
 ) THEN RAISE EXCEPTION 'release policy update requires its matching receipt' USING ERRCODE='23514'; END IF;
 NEW.updated_at=clock_timestamp(); RETURN NEW;
END $$;
CREATE TRIGGER release_state_receipt BEFORE UPDATE ON public.release_policy_state
 FOR EACH ROW EXECUTE FUNCTION public.release_policy_receipt_required();
REVOKE ALL ON FUNCTION public.release_policy_immutable(),public.release_policy_receipt_required() FROM PUBLIC;
