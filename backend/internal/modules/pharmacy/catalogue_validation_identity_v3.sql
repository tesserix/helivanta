SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

DO $$
DECLARE
  matches integer;
  constraint_name text;
  definition text;
  predecessor constant text := '(snapshot ->> ''validator_version''::text) = ANY (ARRAY[''catalogue-identity-v1''::text, ''catalogue-identity-v2''::text])';
  replacement constant text := '(snapshot ->> ''validator_version''::text) = ANY (ARRAY[''catalogue-identity-v1''::text, ''catalogue-identity-v2''::text, ''catalogue-identity-v3''::text])';
BEGIN
  SELECT count(*) INTO matches FROM pg_constraint
  WHERE conrelid='pharmacy_catalogue_import_validation_chunks'::regclass
    AND contype='c' AND convalidated AND NOT connoinherit
    AND strpos(pg_get_constraintdef(oid), predecessor) > 0;
  IF matches <> 1 THEN
    RAISE EXCEPTION 'unexpected catalogue validation v3 predecessor';
  END IF;
  SELECT conname, pg_get_constraintdef(oid) INTO constraint_name, definition
  FROM pg_constraint
  WHERE conrelid='pharmacy_catalogue_import_validation_chunks'::regclass
    AND contype='c' AND convalidated AND NOT connoinherit
    AND strpos(pg_get_constraintdef(oid), predecessor) > 0;
  EXECUTE format('ALTER TABLE pharmacy_catalogue_import_validation_chunks DROP CONSTRAINT %I', constraint_name);
  EXECUTE format('ALTER TABLE pharmacy_catalogue_import_validation_chunks ADD CONSTRAINT %I %s', constraint_name, replace(definition, predecessor, replacement));
END
$$;
