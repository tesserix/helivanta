SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
CREATE FUNCTION supply_reference_endpoint_valid(value text)RETURNS boolean LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE parts text[];address inet;port integer;
BEGIN
 parts:=regexp_match(value,'^http://(127\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}|\[::1\]):([1-9][0-9]{0,4})$');
 IF parts IS NULL THEN RETURN false;END IF;
 address:=trim(both '[]' from parts[1])::inet;port:=parts[2]::integer;
 RETURN port BETWEEN 1 AND 65535 AND(address<<=inet '127.0.0.0/8'OR address=inet '::1')
 AND value='http://'||CASE WHEN address=inet '::1'THEN '[::1]'ELSE host(address)END||':'||port::text;
EXCEPTION WHEN invalid_text_representation OR numeric_value_out_of_range THEN RETURN false;
END $$;
CREATE FUNCTION supply_reference_connection_scope(t uuid,product text,org uuid,location uuid,h uuid,d uuid,write_access boolean)RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT COALESCE(t=NULLIF(current_setting('app.tenant_id',true),'')::uuid
 AND product=current_setting('app.supply_order_product',true)
 AND org=NULLIF(current_setting('app.supply_order_organization',true),'')::uuid
 AND location=NULLIF(current_setting('app.supply_order_location',true),'')::uuid
 AND current_setting('app.supply_order_mode',true)IN('seller_read','seller_write')
 AND current_setting('app.supplier_exchange_mode',true)IN('connection_read','connection_write','transmission_read','transmission_write')
 AND(NOT write_access OR(current_setting('app.supply_order_mode',true)='seller_write'AND current_setting('app.supplier_exchange_mode',true)='connection_write'))
 AND((h IS NULL AND d IS NULL AND COALESCE(current_setting('app.supply_order_hospital',true),'')=''AND COALESCE(current_setting('app.supply_order_department',true),'')='')
 OR(product='pharmacy'AND h IS NOT NULL AND d IS NOT NULL
 AND h=NULLIF(current_setting('app.supply_order_hospital',true),'')::uuid
 AND d=NULLIF(current_setting('app.supply_order_department',true),'')::uuid)),false)
$$;
CREATE TABLE supply_supplier_reference_connections(
 tenant_id uuid NOT NULL,id uuid NOT NULL CHECK(substring(id::text,15,1)='7'AND substring(id::text,20,1)IN('8','9','a','b')),
 version bigint NOT NULL CHECK(version BETWEEN 1 AND 9007199254740991),
 source_product text NOT NULL CHECK(source_product IN('supply','pharmacy')),
 source_organization_id uuid NOT NULL CHECK(substring(source_organization_id::text,15,1)='7'AND substring(source_organization_id::text,20,1)IN('8','9','a','b')),
 source_location_id uuid NOT NULL CHECK(substring(source_location_id::text,15,1)='7'AND substring(source_location_id::text,20,1)IN('8','9','a','b')),
 source_hospital_id uuid,source_department_id uuid,
 name text NOT NULL CHECK(length(name)BETWEEN 6 AND 100 AND left(name,5)='TEST 'AND btrim(name)=name AND name!~'[[:cntrl:]]'),
 profile text NOT NULL CHECK(profile='helivanta-synthetic-supplier.v1'),
 endpoint text NOT NULL CHECK(COALESCE(supply_reference_endpoint_valid(endpoint),false)),
 credential_reference text NOT NULL CHECK(credential_reference='synthetic-test/'||tenant_id::text||'/'||id::text),
 status text NOT NULL CHECK(status IN('active','disabled')),
 reason text NOT NULL CHECK(length(reason)BETWEEN 1 AND 500 AND btrim(reason)=reason AND reason!~'[[:cntrl:]]'),
 valid_from timestamptz NOT NULL CHECK(isfinite(valid_from)),expires_at timestamptz NOT NULL CHECK(isfinite(expires_at)),recorded_at timestamptz NOT NULL CHECK(isfinite(recorded_at)),
 actor_subject text NOT NULL CHECK(length(actor_subject)BETWEEN 1 AND 200 AND btrim(actor_subject)=actor_subject AND actor_subject!~'[[:cntrl:]]'),
 actor_staff_id uuid NOT NULL CHECK(actor_staff_id<>'00000000-0000-0000-0000-000000000000'AND substring(actor_staff_id::text,20,1)IN('8','9','a','b')),
 configuration_sha256 text NOT NULL CHECK(configuration_sha256~'^[a-f0-9]{64}$'),
 PRIMARY KEY(tenant_id,id,version),
 CHECK(expires_at>valid_from AND(status<>'active'OR expires_at>recorded_at)),
 CHECK((source_hospital_id IS NULL AND source_department_id IS NULL)OR(source_product='pharmacy'AND source_hospital_id IS NOT NULL AND source_hospital_id<>'00000000-0000-0000-0000-000000000000'AND source_department_id IS NOT NULL AND substring(source_department_id::text,15,1)='7'AND substring(source_department_id::text,20,1)IN('8','9','a','b')))
);
ALTER TABLE supply_supplier_reference_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE supply_supplier_reference_connections FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON supply_supplier_reference_connections USING(hms_tenant_visible(tenant_id)AND supply_reference_connection_scope(tenant_id,source_product,source_organization_id,source_location_id,source_hospital_id,source_department_id,false))
 WITH CHECK(supply_reference_connection_scope(tenant_id,source_product,source_organization_id,source_location_id,source_hospital_id,source_department_id,true)
 AND actor_subject=current_setting('app.actor_subject',true)AND actor_staff_id=NULLIF(current_setting('app.supply_order_actor_staff',true),'')::uuid);
CREATE FUNCTION supply_reference_connection_validate()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE prior record;
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended(NEW.tenant_id::text||':supplier-reference-connection:'||NEW.id::text,0));
 IF NEW.recorded_at<transaction_timestamp()OR NEW.recorded_at>clock_timestamp()THEN RAISE EXCEPTION 'invalid supplier reference configuration observation' USING ERRCODE='23514';END IF;
 SELECT version,source_product,source_organization_id,source_location_id,source_hospital_id,source_department_id,recorded_at INTO prior
 FROM supply_supplier_reference_connections WHERE tenant_id=NEW.tenant_id AND id=NEW.id ORDER BY version DESC LIMIT 1 FOR UPDATE;
 IF FOUND THEN
  IF NEW.version<>prior.version+1 OR NEW.recorded_at<prior.recorded_at
  OR(NEW.source_product,NEW.source_organization_id,NEW.source_location_id,NEW.source_hospital_id,NEW.source_department_id)IS DISTINCT FROM(prior.source_product,prior.source_organization_id,prior.source_location_id,prior.source_hospital_id,prior.source_department_id)THEN
   RAISE EXCEPTION 'supplier reference configuration changed' USING ERRCODE='23514';
  END IF;
 ELSIF NEW.version<>1 THEN RAISE EXCEPTION 'supplier reference configuration origin missing' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER supply_reference_connection_validate BEFORE INSERT ON supply_supplier_reference_connections FOR EACH ROW EXECUTE FUNCTION supply_reference_connection_validate();
CREATE TRIGGER supply_reference_connection_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON supply_supplier_reference_connections FOR EACH STATEMENT EXECUTE FUNCTION supply_history_immutable();
CREATE FUNCTION supply_reference_connection_audit()RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(NEW.tenant_id,NEW.actor_subject,'supplier_reference_connection_configured','supply_supplier_reference_connections',NEW.id);
 RETURN NEW;
END $$;
CREATE TRIGGER supply_reference_connection_audit AFTER INSERT ON supply_supplier_reference_connections FOR EACH ROW EXECUTE FUNCTION supply_reference_connection_audit();
