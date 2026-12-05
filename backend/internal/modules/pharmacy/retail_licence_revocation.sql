SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';

CREATE OR REPLACE FUNCTION pharmacy_outlet_retail_licence_in_force(tenant uuid,outlet uuid,day date)
RETURNS boolean LANGUAGE plpgsql VOLATILE AS $$
DECLARE ids uuid[]; item uuid;
BEGIN
 SELECT array_agg(l.id ORDER BY l.id) INTO ids FROM (
  SELECT id FROM pharmacy_outlet_licences
  WHERE tenant_id=tenant AND outlet_id=outlet AND licence_kind='retail'
   AND day BETWEEN valid_from AND valid_until ORDER BY id LIMIT 129
 ) l;
 IF cardinality(ids)>128 THEN
  RAISE EXCEPTION 'licence verification capacity exceeded' USING ERRCODE='54000';
 END IF;
 FOREACH item IN ARRAY COALESCE(ids,ARRAY[]::uuid[]) LOOP
  PERFORM pg_advisory_xact_lock_shared(hashtextextended(tenant::text||':pharmacy-licence:'||outlet::text||':'||item::text,0));
 END LOOP;
 RETURN EXISTS(
  SELECT 1 FROM pharmacy_outlet_licences l
  JOIN pharmacy_outlet_licence_reviews r ON (r.tenant_id,r.outlet_id,r.licence_id)=(l.tenant_id,l.outlet_id,l.id)
  JOIN pharmacy_outlets o ON (o.tenant_id,o.id)=(l.tenant_id,l.outlet_id)
  WHERE l.tenant_id=tenant AND l.outlet_id=outlet AND l.id=ANY(ids)
   AND l.licence_kind='retail' AND r.decision='approved'
   AND day BETWEEN l.valid_from AND l.valid_until
   AND NOT EXISTS(SELECT 1 FROM pharmacy_licence_revocations v
    WHERE (v.tenant_id,v.outlet_id,v.licence_id)=(l.tenant_id,l.outlet_id,l.id)
     AND (timezone(o.timezone,v.revoked_at))::date<=day)
 );
END $$;
