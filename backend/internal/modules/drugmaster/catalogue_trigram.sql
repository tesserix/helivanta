DO $$
BEGIN
 IF EXISTS (SELECT 1 FROM pg_extension WHERE extname='pg_trgm' AND extnamespace<>'public'::regnamespace) THEN
  RAISE EXCEPTION 'pg_trgm must be installed in public; no automatic extension move is authorized';
 END IF;
END
$$;
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
