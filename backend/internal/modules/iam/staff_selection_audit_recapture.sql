-- practitioner_worker_audit_bound is a restrictive audit_events INSERT policy that an
-- older database can receive after the staff-selection seal was captured. Re-seal only
-- if that policy is the sole difference; any other drift keeps failing the guards.
DO $recapture$
DECLARE
 policy_check text;policy_roles text;
BEGIN
 IF iam_assignment_governance_integrity()IS DISTINCT FROM true OR iam_operating_governance_integrity()IS DISTINCT FROM true THEN
  RAISE EXCEPTION 'Staff selection recapture requires unchanged prior governance authority';
 END IF;
 IF iam_staff_selection_integrity()IS NOT DISTINCT FROM true THEN
  RETURN;
 END IF;
 SELECT pg_get_expr(p.polwithcheck,p.polrelid),string_agg(quote_ident(r.rolname),',')INTO policy_check,policy_roles
 FROM pg_policy p JOIN pg_roles r ON r.oid=ANY(p.polroles)
 WHERE p.polrelid='audit_events'::regclass AND p.polname='practitioner_worker_audit_bound'AND NOT p.polpermissive AND p.polcmd='a'AND p.polqual IS NULL AND p.polwithcheck IS NOT NULL
 GROUP BY p.polwithcheck,p.polrelid;
 IF policy_check IS NULL OR policy_roles IS DISTINCT FROM 'helivanta_practitioner_evidence_worker' THEN
  RAISE EXCEPTION 'Staff selection authority changed beyond the practitioner audit policy';
 END IF;
 DROP POLICY practitioner_worker_audit_bound ON audit_events;
 IF iam_staff_selection_integrity()IS DISTINCT FROM true THEN
  RAISE EXCEPTION 'Staff selection authority changed beyond the practitioner audit policy';
 END IF;
 EXECUTE format('CREATE POLICY practitioner_worker_audit_bound ON audit_events AS RESTRICTIVE FOR INSERT TO %s WITH CHECK(%s)',policy_roles,policy_check);
 PERFORM iam_staff_selection_capture_integrity();
 IF iam_staff_selection_integrity()IS DISTINCT FROM true THEN
  RAISE EXCEPTION 'Staff selection recapture did not restore the seal';
 END IF;
END $recapture$;
