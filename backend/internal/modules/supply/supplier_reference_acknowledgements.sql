SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
CREATE TABLE supply_supplier_reference_acknowledgements(
 tenant_id uuid NOT NULL,id uuid NOT NULL CHECK(substring(id::text,15,1)='7'AND substring(id::text,20,1)IN('8','9','a','b')),
 transmission_id uuid NOT NULL,transmission_intent_sha256 text NOT NULL CHECK(transmission_intent_sha256~'^[a-f0-9]{64}$'),
 evidence_sha256 text NOT NULL CHECK(evidence_sha256~'^[a-f0-9]{64}$'),
 actor_subject text NOT NULL CHECK(length(actor_subject)BETWEEN 1 AND 200 AND btrim(actor_subject)=actor_subject AND actor_subject!~'[[:cntrl:]]'),
 actor_staff_id uuid NOT NULL CHECK(actor_staff_id<>'00000000-0000-0000-0000-000000000000'AND substring(actor_staff_id::text,20,1)IN('8','9','a','b')),
 body jsonb NOT NULL,recorded_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,id),UNIQUE(tenant_id,transmission_id),
 FOREIGN KEY(tenant_id,transmission_id)REFERENCES supply_supplier_reference_transmissions(tenant_id,id)ON DELETE RESTRICT,
 CHECK(octet_length(body::text)<=65536 AND COALESCE(supply_reference_acknowledgement_evidence_shape(body),false)),
 CHECK(body->>'id'IS NOT DISTINCT FROM id::text AND body->>'owner_tenant_id'IS NOT DISTINCT FROM tenant_id::text AND body->>'transmission_id'IS NOT DISTINCT FROM transmission_id::text),
 CHECK(body->>'transmission_intent_sha256'IS NOT DISTINCT FROM transmission_intent_sha256 AND body->>'evidence_sha256'IS NOT DISTINCT FROM evidence_sha256),
 CHECK(body->>'actor_subject'IS NOT DISTINCT FROM actor_subject AND body->>'actor_staff_id'IS NOT DISTINCT FROM actor_staff_id::text),
 CHECK(jsonb_typeof(body->'recorded_at')='string'AND(body->>'recorded_at')::timestamptz IS NOT DISTINCT FROM recorded_at)
);
ALTER TABLE supply_supplier_reference_acknowledgements ENABLE ROW LEVEL SECURITY;
ALTER TABLE supply_supplier_reference_acknowledgements FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON supply_supplier_reference_acknowledgements USING(
 hms_tenant_visible(tenant_id) AND tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid
 AND EXISTS(SELECT 1 FROM supply_supplier_reference_transmissions p WHERE p.tenant_id=supply_supplier_reference_acknowledgements.tenant_id AND p.id=transmission_id))
 WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid
 AND current_setting('app.supply_order_mode',true)IN('seller_read','seller_write')
 AND current_setting('app.supplier_exchange_mode',true)='transmission_write'
 AND actor_subject=current_setting('app.actor_subject',true)AND actor_staff_id=NULLIF(current_setting('app.supply_order_actor_staff',true),'')::uuid
 AND EXISTS(SELECT 1 FROM supply_supplier_reference_transmissions p WHERE p.tenant_id=supply_supplier_reference_acknowledgements.tenant_id AND p.id=transmission_id));
CREATE FUNCTION supply_reference_acknowledgement_validate()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE source record;
BEGIN
 SELECT body,intent_sha256,recorded_at INTO source FROM supply_supplier_reference_transmissions WHERE tenant_id=NEW.tenant_id AND id=NEW.transmission_id FOR SHARE;
 IF NOT FOUND OR source.intent_sha256<>NEW.transmission_intent_sha256 OR NEW.recorded_at<source.recorded_at
 OR NEW.recorded_at<transaction_timestamp()OR NEW.recorded_at>clock_timestamp()
 OR NOT COALESCE(supply_reference_acknowledgement_valid(source.body->'document',NEW.body->'acknowledgement'),false)THEN
  RAISE EXCEPTION 'invalid supplier reference acknowledgement evidence' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER supply_reference_acknowledgement_validate BEFORE INSERT ON supply_supplier_reference_acknowledgements FOR EACH ROW EXECUTE FUNCTION supply_reference_acknowledgement_validate();
CREATE TRIGGER supply_reference_acknowledgement_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON supply_supplier_reference_acknowledgements FOR EACH STATEMENT EXECUTE FUNCTION supply_history_immutable();
CREATE FUNCTION supply_reference_acknowledgement_audit()RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(NEW.tenant_id,NEW.actor_subject,'supplier_reference_acknowledgement_recorded','supply_supplier_reference_acknowledgements',NEW.id);
 RETURN NEW;
END $$;
CREATE TRIGGER supply_reference_acknowledgement_audit AFTER INSERT ON supply_supplier_reference_acknowledgements FOR EACH ROW EXECUTE FUNCTION supply_reference_acknowledgement_audit();
