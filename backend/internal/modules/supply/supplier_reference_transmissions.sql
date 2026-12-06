SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';

CREATE FUNCTION supply_reference_transmission_scope(t uuid,oid uuid,product text,org uuid,location uuid,h uuid,d uuid,write_access boolean)RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT COALESCE(t=NULLIF(current_setting('app.tenant_id',true),'')::uuid
 AND current_setting('app.supply_order_mode',true)IN('seller_read','seller_write')
 AND current_setting('app.supplier_exchange_mode',true)IN('transmission_read','transmission_write')
 AND(NOT write_access OR(current_setting('app.supply_order_mode',true)='seller_write'AND current_setting('app.supplier_exchange_mode',true)='transmission_write'))
 AND product=current_setting('app.supply_order_product',true)
 AND org=NULLIF(current_setting('app.supply_order_organization',true),'')::uuid
 AND location=NULLIF(current_setting('app.supply_order_location',true),'')::uuid
 AND EXISTS(SELECT 1 FROM supply_purchase_orders o WHERE o.tenant_id=t AND o.id=oid AND o.side='seller'
 AND o.source_product=product AND o.source_organization_id=org AND o.source_location_id=location
 AND((h IS NULL AND d IS NULL AND o.body#>>'{terms,seller,hospital_id}'IS NULL)
 OR(h IS NOT NULL AND d IS NOT NULL AND o.body#>>'{terms,seller,hospital_id}'=h::text
 AND h=NULLIF(current_setting('app.supply_order_hospital',true),'')::uuid
 AND d=NULLIF(current_setting('app.supply_order_department',true),'')::uuid))),false)
$$;

CREATE TABLE supply_supplier_reference_transmissions(
 tenant_id uuid NOT NULL,id uuid NOT NULL CHECK(substring(id::text,15,1)='7'AND substring(id::text,20,1)IN('8','9','a','b')),
 order_id uuid NOT NULL,connection_id uuid NOT NULL CHECK(substring(connection_id::text,15,1)IN('4','7')AND substring(connection_id::text,20,1)IN('8','9','a','b')),
 connection_version bigint NOT NULL CHECK(connection_version BETWEEN 1 AND 9007199254740991),
 connection_sha256 text NOT NULL CHECK(connection_sha256~'^[a-f0-9]{64}$'),
 source_product text NOT NULL CHECK(source_product IN('supply','pharmacy')),
 source_organization_id uuid NOT NULL,source_location_id uuid NOT NULL,
 source_hospital_id uuid,source_department_id uuid,
 source_order_version bigint NOT NULL CHECK(source_order_version BETWEEN 1 AND 9007199254740991),
 source_buyer_epoch bigint NOT NULL CHECK(source_buyer_epoch BETWEEN 1 AND 9007199254740991),
 source_input_sha256 text NOT NULL CHECK(source_input_sha256~'^[a-f0-9]{64}$'),
 intent_sha256 text NOT NULL CHECK(intent_sha256~'^[a-f0-9]{64}$'),
 actor_subject text NOT NULL CHECK(length(actor_subject)BETWEEN 1 AND 200 AND btrim(actor_subject)=actor_subject AND actor_subject!~'[[:cntrl:]]'),
 actor_staff_id uuid NOT NULL CHECK(actor_staff_id<>'00000000-0000-0000-0000-000000000000'AND substring(actor_staff_id::text,20,1)IN('8','9','a','b')),
 body jsonb NOT NULL,recorded_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,id),UNIQUE(tenant_id,order_id,connection_id),
 FOREIGN KEY(tenant_id,order_id)REFERENCES supply_purchase_orders(tenant_id,id)ON DELETE RESTRICT,
 CHECK((source_hospital_id IS NULL)=(source_department_id IS NULL)),
 CHECK(octet_length(body::text)<=65536 AND COALESCE(supply_reference_transmission_shape(body),false)),
 CHECK(body->>'id'IS NOT DISTINCT FROM id::text AND body->>'owner_tenant_id'IS NOT DISTINCT FROM tenant_id::text AND body->>'order_id'IS NOT DISTINCT FROM order_id::text),
 CHECK(body->>'source_product'IS NOT DISTINCT FROM source_product AND body->>'source_organization_id'IS NOT DISTINCT FROM source_organization_id::text AND body->>'source_location_id'IS NOT DISTINCT FROM source_location_id::text),
 CHECK(body->>'source_hospital_id'IS NOT DISTINCT FROM source_hospital_id::text AND body->>'source_department_id'IS NOT DISTINCT FROM source_department_id::text),
 CHECK(jsonb_typeof(body->'source_order_version')='number'AND body->>'source_order_version'IS NOT DISTINCT FROM source_order_version::text),
 CHECK(jsonb_typeof(body->'source_buyer_epoch')='number'AND body->>'source_buyer_epoch'IS NOT DISTINCT FROM source_buyer_epoch::text),
 CHECK(jsonb_typeof(body->'connection_version')='number'AND body->>'connection_version'IS NOT DISTINCT FROM connection_version::text
 AND body->>'connection_sha256'IS NOT DISTINCT FROM connection_sha256
 AND jsonb_typeof(body#>'{input,expected_connection_version}')='number'AND body#>>'{input,expected_connection_version}'IS NOT DISTINCT FROM connection_version::text),
 CHECK(body->>'source_input_sha256'IS NOT DISTINCT FROM source_input_sha256 AND body->>'intent_sha256'IS NOT DISTINCT FROM intent_sha256),
 CHECK(body->>'actor_subject'IS NOT DISTINCT FROM actor_subject AND body->>'actor_staff_id'IS NOT DISTINCT FROM actor_staff_id::text),
 CHECK(jsonb_typeof(body->'recorded_at')='string'AND(body->>'recorded_at')::timestamptz IS NOT DISTINCT FROM recorded_at),
 CHECK(body#>>'{document,order_id}'IS NOT DISTINCT FROM order_id::text AND body#>>'{document,connection_id}'IS NOT DISTINCT FROM connection_id::text AND body#>>'{document,revision}'IS NOT DISTINCT FROM source_buyer_epoch::text),
 CHECK(jsonb_typeof(body#>'{input,expected_order_version}')='number'AND body#>>'{input,expected_order_version}'IS NOT DISTINCT FROM source_order_version::text AND body#>>'{input,connection_id}'IS NOT DISTINCT FROM connection_id::text),
 CHECK(jsonb_typeof(body#>'{input,reason}')='string'AND length(body#>>'{input,reason}')BETWEEN 1 AND 500 AND btrim(body#>>'{input,reason}')=body#>>'{input,reason}'AND(body#>>'{input,reason}')!~'[[:cntrl:]]')
);
CREATE INDEX supply_supplier_reference_transmission_page ON supply_supplier_reference_transmissions(tenant_id,source_product,source_organization_id,source_location_id,recorded_at DESC,id DESC);
ALTER TABLE supply_supplier_reference_transmissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE supply_supplier_reference_transmissions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON supply_supplier_reference_transmissions USING(
 hms_tenant_visible(tenant_id) AND supply_reference_transmission_scope(tenant_id,order_id,source_product,source_organization_id,source_location_id,source_hospital_id,source_department_id,false))
 WITH CHECK(supply_reference_transmission_scope(tenant_id,order_id,source_product,source_organization_id,source_location_id,source_hospital_id,source_department_id,true)
 AND actor_subject=current_setting('app.actor_subject',true)AND actor_staff_id=NULLIF(current_setting('app.supply_order_actor_staff',true),'')::uuid);

CREATE FUNCTION supply_reference_transmission_validate()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE source record;at timestamptz:=clock_timestamp();
BEGIN
 IF NOT COALESCE(supply_reference_transmission_shape(NEW.body),false) THEN RAISE EXCEPTION 'invalid supplier reference transmission shape' USING ERRCODE='23514';END IF;
 SELECT side,version,body,source_product,source_organization_id,source_location_id,updated_at INTO source FROM supply_purchase_orders WHERE tenant_id=NEW.tenant_id AND id=NEW.order_id FOR SHARE;
 IF NOT FOUND OR source.side<>'seller' OR source.version<>NEW.source_order_version
 OR source.body->>'remote_phase'IS DISTINCT FROM 'approved'OR source.body->>'status'NOT IN('incoming','accepted')
 OR source.body->>'remote_epoch'IS DISTINCT FROM NEW.source_buyer_epoch::text OR source.body->>'input_sha256'IS DISTINCT FROM NEW.source_input_sha256
 OR source.source_product<>NEW.source_product OR source.source_organization_id<>NEW.source_organization_id OR source.source_location_id<>NEW.source_location_id
 OR source.body#>>'{terms,seller,hospital_id}'IS DISTINCT FROM NEW.source_hospital_id::text
 OR NEW.recorded_at<transaction_timestamp()OR NEW.recorded_at>at OR NEW.recorded_at<source.updated_at
 OR at>=(source.body#>>'{input,expires_at}')::timestamptz OR at>=(source.body#>>'{terms,expires_at}')::timestamptz THEN
  RAISE EXCEPTION 'supplier reference transmission source changed' USING ERRCODE='23514';
 END IF;
 IF jsonb_array_length(NEW.body#>'{document,lines}')<>jsonb_array_length(source.body#>'{input,lines}')
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(source.body#>'{input,lines}') AS source_line(value)
 LEFT JOIN jsonb_array_elements(NEW.body#>'{document,lines}') AS wire_line(value)ON wire_line.value->>'id'=source_line.value->>'id'
 WHERE wire_line.value IS NULL OR wire_line.value->>'units'IS DISTINCT FROM source_line.value->>'quantity_units'
 OR wire_line.value->>'unit_code'IS DISTINCT FROM source_line.value->>'unit_code'
 OR wire_line.value->>'supplier_sku'IS DISTINCT FROM 'TEST-'||upper(source_line.value#>>'{product,product_id}'))THEN
  RAISE EXCEPTION 'supplier reference transmission lines changed' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER supply_reference_transmission_validate BEFORE INSERT ON supply_supplier_reference_transmissions FOR EACH ROW EXECUTE FUNCTION supply_reference_transmission_validate();
CREATE TRIGGER supply_reference_transmission_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON supply_supplier_reference_transmissions FOR EACH STATEMENT EXECUTE FUNCTION supply_history_immutable();
CREATE FUNCTION supply_reference_transmission_audit()RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(NEW.tenant_id,NEW.actor_subject,'supplier_reference_transmission_prepared','supply_supplier_reference_transmissions',NEW.id);
 RETURN NEW;
END $$;
CREATE TRIGGER supply_reference_transmission_audit AFTER INSERT ON supply_supplier_reference_transmissions FOR EACH ROW EXECUTE FUNCTION supply_reference_transmission_audit();
