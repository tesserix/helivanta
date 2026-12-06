SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';

DO $$
DECLARE previous_constraint name;
BEGIN
 SELECT c.conname INTO STRICT previous_constraint
 FROM pg_catalog.pg_constraint c
 WHERE c.conrelid='supply_supplier_reference_transmissions'::regclass AND c.contype='u'
 AND(SELECT array_agg(a.attname ORDER BY k.ordinality)
     FROM unnest(c.conkey)WITH ORDINALITY k(attnum,ordinality)
     JOIN pg_catalog.pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=k.attnum)
    =ARRAY['tenant_id','order_id','connection_id']::name[];

 ALTER TABLE supply_supplier_reference_transmissions
 ADD CONSTRAINT supply_reference_transmission_approval_unique
 UNIQUE(tenant_id,order_id,source_buyer_epoch);

 EXECUTE format('ALTER TABLE supply_supplier_reference_transmissions DROP CONSTRAINT %I',previous_constraint);
END $$;
