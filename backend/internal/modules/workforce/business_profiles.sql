SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
-- #1767: signup intake (onboarding_profile) stays as it was submitted, because the provisioner's
-- workspace replay compares against it; the hospital's current details are versioned beside it.
-- Columns, not a table: every workforce_ tenant table is sealed into the assignment and operating
-- selection inventories, and contact details need no policy of their own.
ALTER TABLE workforce_hospitals
  ADD COLUMN business_profile jsonb
    CHECK (business_profile IS NULL OR (jsonb_typeof(business_profile)='object' AND octet_length(business_profile::text)<=8192)),
  ADD COLUMN business_profile_version bigint NOT NULL DEFAULT 0 CHECK (business_profile_version >= 0),
  ADD CONSTRAINT workforce_business_profile_versioned CHECK ((business_profile IS NULL) = (business_profile_version = 0)),
  ADD CONSTRAINT workforce_business_profile_hospital CHECK (business_profile IS NULL OR establishment_kind = 'hospital');

-- Existing intake becomes version 1. The owner is subject to forced RLS and sees no tenant here, and
-- the row triggers need a tenant and actor, so this one owner-run copy lifts both and restores them.
ALTER TABLE workforce_hospitals NO FORCE ROW LEVEL SECURITY;
ALTER TABLE workforce_hospitals DISABLE TRIGGER USER;
UPDATE workforce_hospitals SET business_profile = onboarding_profile, business_profile_version = 1
  WHERE onboarding_profile IS NOT NULL AND establishment_kind = 'hospital';
ALTER TABLE workforce_hospitals ENABLE TRIGGER USER;
ALTER TABLE workforce_hospitals FORCE ROW LEVEL SECURITY;

-- The database owns the sequence: no profile is version 0, the first is 1, each change is exactly
-- the next one, and a profile is never cleared. Intake is write-once: set by the insert, never changed.
CREATE FUNCTION workforce_business_profile_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    -- Signup intake is the first current profile, whoever inserts it (an older initializer included).
    IF NEW.business_profile IS NULL AND NEW.establishment_kind = 'hospital' THEN
      NEW.business_profile := NEW.onboarding_profile;
    END IF;
    NEW.business_profile_version := CASE WHEN NEW.business_profile IS NULL THEN 0 ELSE 1 END;
    RETURN NEW;
  END IF;
  IF NEW.onboarding_profile IS DISTINCT FROM OLD.onboarding_profile THEN
    RAISE EXCEPTION 'signup intake is write-once' USING ERRCODE='23514';
  END IF;
  IF NEW.business_profile IS DISTINCT FROM OLD.business_profile THEN
    IF NEW.business_profile IS NULL OR NEW.business_profile_version <> OLD.business_profile_version + 1 THEN
      RAISE EXCEPTION 'business profile changes take the next version' USING ERRCODE='23514';
    END IF;
  ELSIF NEW.business_profile_version <> OLD.business_profile_version THEN
    RAISE EXCEPTION 'business profile version changes only with the profile' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER workforce_business_profile_version BEFORE INSERT OR UPDATE ON workforce_hospitals
  FOR EACH ROW EXECUTE FUNCTION workforce_business_profile_version();
