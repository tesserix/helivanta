SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='300s';

-- Published keys are a derived candidate index, never authoritative facts.
CREATE TABLE drugmaster_published_product_search (
 version_id uuid PRIMARY KEY REFERENCES drugmaster_product_versions(id) ON DELETE RESTRICT,
 product_id uuid NOT NULL REFERENCES drugmaster_products(id) ON DELETE RESTRICT,
 search_key text NOT NULL CHECK (length(search_key) BETWEEN 1 AND 200),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE drugmaster_published_molecule_search (
 molecule_id uuid PRIMARY KEY REFERENCES drugmaster_molecules(id) ON DELETE RESTRICT,
 search_key text NOT NULL CHECK (length(search_key) BETWEEN 2 AND 200),
 created_at timestamptz NOT NULL DEFAULT now()
);
-- These tables are still empty; populated GIN indexes follow concurrently.
CREATE INDEX drugmaster_published_product_prefix ON drugmaster_published_product_search (search_key text_pattern_ops);
CREATE INDEX drugmaster_published_product_identity ON drugmaster_published_product_search (product_id);
CREATE INDEX drugmaster_published_molecule_prefix ON drugmaster_published_molecule_search (search_key text_pattern_ops);

REVOKE ALL ON drugmaster_published_product_search,drugmaster_published_molecule_search FROM PUBLIC,hms_app,helivanta_drug_stager,helivanta_drug_approver;
GRANT SELECT ON drugmaster_published_product_search,drugmaster_published_molecule_search TO hms_app,helivanta_drug_approver;
GRANT INSERT ON drugmaster_published_product_search,drugmaster_published_molecule_search TO helivanta_drug_approver;
ALTER TABLE drugmaster_published_product_search ENABLE ROW LEVEL SECURITY;
ALTER TABLE drugmaster_published_product_search FORCE ROW LEVEL SECURITY;
ALTER TABLE drugmaster_published_molecule_search ENABLE ROW LEVEL SECURITY;
ALTER TABLE drugmaster_published_molecule_search FORCE ROW LEVEL SECURITY;
-- Every stored key is already published; source guards protect the insert.
CREATE POLICY drugmaster_published_key_read ON drugmaster_published_product_search
 FOR SELECT TO hms_app,helivanta_drug_approver USING (true);
CREATE POLICY drugmaster_published_key_read ON drugmaster_published_molecule_search
 FOR SELECT TO hms_app,helivanta_drug_approver USING (true);
CREATE POLICY drugmaster_publish_key ON drugmaster_published_product_search
 FOR INSERT TO helivanta_drug_approver WITH CHECK (true);
CREATE POLICY drugmaster_publish_key ON drugmaster_published_molecule_search
 FOR INSERT TO helivanta_drug_approver WITH CHECK (true);

CREATE FUNCTION drugmaster_published_product_search_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,public AS $$
BEGIN
 IF NOT EXISTS (
  SELECT 1 FROM public.drugmaster_product_versions v
  JOIN public.drugmaster_releases r ON r.id=v.release_id
  WHERE v.id=NEW.version_id AND v.product_id=NEW.product_id
   AND v.search_key=NEW.search_key AND r.status='published'
 ) THEN
  RAISE EXCEPTION 'search key must match published source' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION drugmaster_published_molecule_search_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,public AS $$
BEGIN
 IF NOT EXISTS (
  SELECT 1 FROM public.drugmaster_molecules m
  JOIN public.drugmaster_formulation_ingredients i ON i.molecule_id=m.id
  JOIN public.drugmaster_releases r ON r.id=i.release_id
  WHERE m.id=NEW.molecule_id AND m.search_key=NEW.search_key AND r.status='published'
 ) THEN
  RAISE EXCEPTION 'search key must match published source' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER drugmaster_published_product_search_guard BEFORE INSERT ON drugmaster_published_product_search
 FOR EACH ROW EXECUTE FUNCTION drugmaster_published_product_search_guard();
CREATE TRIGGER drugmaster_published_molecule_search_guard BEFORE INSERT ON drugmaster_published_molecule_search
 FOR EACH ROW EXECUTE FUNCTION drugmaster_published_molecule_search_guard();
CREATE TRIGGER drugmaster_published_product_search_immutable BEFORE UPDATE OR DELETE ON drugmaster_published_product_search
 FOR EACH ROW EXECUTE FUNCTION drugmaster_immutable();
CREATE TRIGGER drugmaster_published_molecule_search_immutable BEFORE UPDATE OR DELETE ON drugmaster_published_molecule_search
 FOR EACH ROW EXECUTE FUNCTION drugmaster_immutable();
CREATE TRIGGER drugmaster_published_product_search_no_truncate BEFORE TRUNCATE ON drugmaster_published_product_search
 FOR EACH STATEMENT EXECUTE FUNCTION drugmaster_immutable();
CREATE TRIGGER drugmaster_published_molecule_search_no_truncate BEFORE TRUNCATE ON drugmaster_published_molecule_search
 FOR EACH STATEMENT EXECUTE FUNCTION drugmaster_immutable();

-- Invoker rights: only the existing approver can publish and insert keys.
CREATE FUNCTION drugmaster_publish_search_keys() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,public AS $$
BEGIN
 INSERT INTO public.drugmaster_published_product_search(version_id,product_id,search_key)
  SELECT id,product_id,search_key FROM public.drugmaster_product_versions WHERE release_id=NEW.id;
 INSERT INTO public.drugmaster_published_molecule_search(molecule_id,search_key)
  SELECT DISTINCT m.id,m.search_key FROM public.drugmaster_molecules m
  JOIN public.drugmaster_formulation_ingredients i ON i.molecule_id=m.id
  WHERE i.release_id=NEW.id
  ON CONFLICT (molecule_id) DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER drugmaster_publish_search_keys AFTER UPDATE OF status ON drugmaster_releases
 FOR EACH ROW WHEN (NEW.status='published') EXECUTE FUNCTION drugmaster_publish_search_keys();
REVOKE ALL ON FUNCTION drugmaster_published_product_search_guard(),drugmaster_published_molecule_search_guard(),drugmaster_publish_search_keys() FROM PUBLIC;

-- Forced RLS also binds the migration owner. These policies exist only inside
-- this transaction; the trigger's release-table lock serializes publication.
CREATE POLICY drugmaster_search_backfill ON drugmaster_releases FOR SELECT TO CURRENT_USER USING (true);
CREATE POLICY drugmaster_search_backfill ON drugmaster_product_versions FOR SELECT TO CURRENT_USER USING (true);
CREATE POLICY drugmaster_search_backfill ON drugmaster_molecules FOR SELECT TO CURRENT_USER USING (true);
CREATE POLICY drugmaster_search_backfill ON drugmaster_formulation_ingredients FOR SELECT TO CURRENT_USER USING (true);
CREATE POLICY drugmaster_search_backfill ON drugmaster_published_product_search FOR ALL TO CURRENT_USER USING (true) WITH CHECK (true);
CREATE POLICY drugmaster_search_backfill ON drugmaster_published_molecule_search FOR ALL TO CURRENT_USER USING (true) WITH CHECK (true);
INSERT INTO drugmaster_published_product_search(version_id,product_id,search_key)
 SELECT v.id,v.product_id,v.search_key FROM drugmaster_product_versions v
 JOIN drugmaster_releases r ON r.id=v.release_id WHERE r.status='published';
INSERT INTO drugmaster_published_molecule_search(molecule_id,search_key)
 SELECT DISTINCT m.id,m.search_key FROM drugmaster_molecules m
 JOIN drugmaster_formulation_ingredients i ON i.molecule_id=m.id
 JOIN drugmaster_releases r ON r.id=i.release_id WHERE r.status='published';
DROP POLICY drugmaster_search_backfill ON drugmaster_releases;
DROP POLICY drugmaster_search_backfill ON drugmaster_product_versions;
DROP POLICY drugmaster_search_backfill ON drugmaster_molecules;
DROP POLICY drugmaster_search_backfill ON drugmaster_formulation_ingredients;
DROP POLICY drugmaster_search_backfill ON drugmaster_published_product_search;
DROP POLICY drugmaster_search_backfill ON drugmaster_published_molecule_search;
