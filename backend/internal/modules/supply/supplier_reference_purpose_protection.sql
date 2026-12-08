SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';

DO $predecessor$
BEGIN
 IF NOT supply_operating_choice_integrity() OR NOT supply_partner_shipment_integrity() THEN
  RAISE EXCEPTION 'supply purpose policies changed before reference protection migration' USING ERRCODE='23514';
 END IF;
END $predecessor$;

DO $policies$
DECLARE target text;
BEGIN
 FOREACH target IN ARRAY ARRAY['supply_supplier_reference_connections','supply_supplier_reference_transmissions','supply_supplier_reference_acknowledgements'] LOOP
  IF NOT EXISTS(SELECT 1 FROM pg_class c WHERE c.oid=to_regclass('public.'||target) AND c.relrowsecurity AND c.relforcerowsecurity) THEN
   RAISE EXCEPTION 'reference table row security unavailable' USING ERRCODE='23514';
  END IF;
  EXECUTE format('CREATE POLICY operating_choice_purpose ON %I AS RESTRICTIVE USING(hms_tenant_visible(tenant_id)AND COALESCE(current_setting(''app.supply_operating_choices'',true),'''')='''')WITH CHECK(tenant_id=NULLIF(current_setting(''app.tenant_id'',true),'''')::uuid AND COALESCE(current_setting(''app.supply_operating_choices'',true),'''')='''')',target);
  EXECUTE format('CREATE POLICY operating_choice_delete ON %I AS RESTRICTIVE FOR DELETE USING(hms_tenant_visible(tenant_id)AND COALESCE(current_setting(''app.supply_operating_choices'',true),'''')='''')',target);
  EXECUTE format('CREATE POLICY partner_shipment_purpose ON %I AS RESTRICTIVE USING(hms_tenant_visible(tenant_id)AND COALESCE(current_setting(''app.supply_partner_shipments'',true),'''')='''')WITH CHECK(tenant_id=NULLIF(current_setting(''app.tenant_id'',true),'''')::uuid AND COALESCE(current_setting(''app.supply_partner_shipments'',true),'''')='''')',target);
  EXECUTE format('CREATE POLICY partner_shipment_delete ON %I AS RESTRICTIVE FOR DELETE USING(hms_tenant_visible(tenant_id)AND COALESCE(current_setting(''app.supply_partner_shipments'',true),'''')='''')',target);
 END LOOP;
END $policies$;

DO $integrity$
DECLARE policies text;functions text;policy_count bigint;
BEGIN
 SELECT string_agg(format('(%L::regclass,%L,%L)',p.polrelid::regclass::text,p.polname,md5(p.polcmd::text||p.polpermissive::text||p.polroles::text||COALESCE(pg_get_expr(p.polqual,p.polrelid),'')||COALESCE(pg_get_expr(p.polwithcheck,p.polrelid),''))),','),count(*)INTO policies,policy_count
 FROM pg_policy p JOIN pg_class c ON c.oid=p.polrelid JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname=current_schema()AND(c.relname IN('supply_parties','supply_premises')OR starts_with(c.relname,'supply_')AND p.polname IN('operating_choice_purpose','operating_choice_delete'));
 SELECT string_agg(format('(%L,%L)',p.oid::regprocedure::text,md5(pg_get_functiondef(p.oid))),',')INTO functions FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE n.nspname=current_schema()AND p.proname='supply_operating_choice_context';
 EXECUTE format($definition$CREATE OR REPLACE FUNCTION supply_operating_choice_integrity()RETURNS boolean LANGUAGE sql STABLE AS $body$
 SELECT NOT EXISTS(SELECT 1 FROM(VALUES %s)expected(relation,name,digest)LEFT JOIN pg_policy p ON p.polrelid=expected.relation AND p.polname=expected.name
 WHERE p.oid IS NULL OR md5(p.polcmd::text||p.polpermissive::text||p.polroles::text||COALESCE(pg_get_expr(p.polqual,p.polrelid),'')||COALESCE(pg_get_expr(p.polwithcheck,p.polrelid),''))<>expected.digest)
 AND(SELECT count(*)FROM pg_policy p JOIN pg_class c ON c.oid=p.polrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=current_schema()AND(c.relname IN('supply_parties','supply_premises')OR starts_with(c.relname,'supply_')AND p.polname IN('operating_choice_purpose','operating_choice_delete')))=%s
 AND NOT EXISTS(SELECT 1 FROM(VALUES %s)expected(name,digest)LEFT JOIN pg_proc p ON p.oid=to_regprocedure(expected.name)WHERE p.oid IS NULL OR md5(pg_get_functiondef(p.oid))<>expected.digest)
 $body$ $definition$,policies,policy_count,functions);
END $integrity$;
DO $integrity$
DECLARE policies text;functions text;policy_count bigint;
BEGIN
 SELECT string_agg(format('(%L::regclass,%L,%L)',c.relname,p.polname,md5(p.polcmd::text||p.polpermissive::text||p.polroles::text||COALESCE(pg_get_expr(p.polqual,p.polrelid),'')||COALESCE(pg_get_expr(p.polwithcheck,p.polrelid),''))),','ORDER BY c.relname,p.polname),count(*)INTO policies,policy_count
 FROM pg_policy p JOIN pg_class c ON c.oid=p.polrelid JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname=current_schema()AND starts_with(c.relname,'supply_')AND(p.polname IN('partner_shipment_purpose','partner_shipment_delete')OR c.relname IN('supply_purchase_orders','supply_supplier_dispatched_shipments')AND p.polname='tenant_isolation');
 SELECT format('(%L,%L)',p.oid::regprocedure::text,md5(pg_get_functiondef(p.oid)))INTO STRICT functions FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname=current_schema()AND p.proname='supply_partner_shipment_order';
 EXECUTE format($definition$CREATE OR REPLACE FUNCTION supply_partner_shipment_integrity()RETURNS boolean LANGUAGE sql STABLE AS $body$
 SELECT NOT EXISTS(SELECT 1 FROM(VALUES %s)expected(relation,name,digest)LEFT JOIN pg_policy p ON p.polrelid=expected.relation AND p.polname=expected.name
 WHERE p.oid IS NULL OR md5(p.polcmd::text||p.polpermissive::text||p.polroles::text||COALESCE(pg_get_expr(p.polqual,p.polrelid),'')||COALESCE(pg_get_expr(p.polwithcheck,p.polrelid),''))<>expected.digest)
 AND(SELECT count(*)FROM pg_policy p JOIN pg_class c ON c.oid=p.polrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=current_schema()AND starts_with(c.relname,'supply_')AND(p.polname IN('partner_shipment_purpose','partner_shipment_delete')OR c.relname IN('supply_purchase_orders','supply_supplier_dispatched_shipments')AND p.polname='tenant_isolation'))=%s
 AND NOT EXISTS(SELECT 1 FROM(VALUES %s)expected(name,digest)LEFT JOIN pg_proc p ON p.oid=to_regprocedure(expected.name)WHERE p.oid IS NULL OR md5(pg_get_functiondef(p.oid))<>expected.digest)
 $body$ $definition$,policies,policy_count,functions);
END $integrity$;
