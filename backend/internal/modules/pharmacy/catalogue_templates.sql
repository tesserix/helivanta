CREATE TABLE pharmacy_catalogue_template_revisions (
 id uuid NOT NULL CHECK (substring(id::text,15,1)='7'),
 tenant_id uuid NOT NULL,
 outlet_id uuid NOT NULL,
 template_id uuid NOT NULL CHECK (substring(template_id::text,15,1)='7'),
 version bigint NOT NULL CHECK (version BETWEEN 1 AND 9007199254740991),
 actor_subject text NOT NULL CHECK (length(btrim(actor_subject)) BETWEEN 1 AND 200),
 request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
 snapshot jsonb NOT NULL CHECK (jsonb_typeof(snapshot)='object'),
 sources jsonb NOT NULL CHECK (jsonb_typeof(sources)='array' AND jsonb_array_length(sources) BETWEEN 1 AND 100),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (tenant_id,outlet_id,id),
 UNIQUE (tenant_id,outlet_id,template_id,version),
 FOREIGN KEY (tenant_id,outlet_id) REFERENCES pharmacy_outlets (tenant_id,id),
 CHECK (COALESCE(snapshot->>'id'=id::text AND snapshot->>'outlet_id'=outlet_id::text
  AND snapshot->>'template_id'=template_id::text AND (snapshot->>'version')::bigint=version
  AND snapshot->>'actor_subject'=actor_subject
  AND jsonb_typeof(snapshot->'lines')='array'
  AND jsonb_array_length(snapshot->'lines')=jsonb_array_length(sources),false))
);
ALTER TABLE pharmacy_catalogue_template_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_catalogue_template_revisions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pharmacy_catalogue_template_revisions
 USING (hms_tenant_visible(tenant_id) AND pharmacy_outlet_allowed(tenant_id,outlet_id,false))
 WITH CHECK (pharmacy_outlet_allowed(tenant_id,outlet_id,true));
CREATE INDEX pharmacy_catalogue_template_history ON pharmacy_catalogue_template_revisions
 (tenant_id,outlet_id,template_id,created_at DESC,id DESC);
CREATE TRIGGER pharmacy_catalogue_template_audit AFTER INSERT ON pharmacy_catalogue_template_revisions
 FOR EACH ROW EXECUTE FUNCTION audit_record_change();
CREATE TRIGGER pharmacy_catalogue_template_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON pharmacy_catalogue_template_revisions
 FOR EACH STATEMENT EXECUTE FUNCTION pharmacy_catalogue_immutable();
