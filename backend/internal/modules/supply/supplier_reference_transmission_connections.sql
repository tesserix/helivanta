SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
ALTER TABLE supply_supplier_reference_transmissions ADD CONSTRAINT supply_reference_transmission_connection_fk
 FOREIGN KEY(tenant_id,connection_id,connection_version)REFERENCES supply_supplier_reference_connections(tenant_id,id,version)ON DELETE RESTRICT;
CREATE FUNCTION supply_reference_transmission_connection_validate()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE configuration record;at timestamptz;
BEGIN
 PERFORM pg_advisory_xact_lock(hashtextextended(NEW.tenant_id::text||':supplier-reference-connection:'||NEW.connection_id::text,0));
 SELECT version,configuration_sha256,source_product,source_organization_id,source_location_id,source_hospital_id,source_department_id,status,valid_from,expires_at,recorded_at
 INTO configuration FROM supply_supplier_reference_connections WHERE tenant_id=NEW.tenant_id AND id=NEW.connection_id ORDER BY version DESC LIMIT 1;
 at:=clock_timestamp();
 IF NOT FOUND OR configuration.version<>NEW.connection_version OR configuration.configuration_sha256<>NEW.connection_sha256
 OR(configuration.source_product,configuration.source_organization_id,configuration.source_location_id,configuration.source_hospital_id,configuration.source_department_id)IS DISTINCT FROM(NEW.source_product,NEW.source_organization_id,NEW.source_location_id,NEW.source_hospital_id,NEW.source_department_id)
 OR configuration.status<>'active'OR NEW.recorded_at<configuration.recorded_at OR NEW.recorded_at<configuration.valid_from OR at>=configuration.expires_at THEN
  RAISE EXCEPTION 'supplier reference connection changed' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER supply_reference_transmission_connection_validate BEFORE INSERT ON supply_supplier_reference_transmissions FOR EACH ROW EXECUTE FUNCTION supply_reference_transmission_connection_validate();
