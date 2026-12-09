SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';

-- Only IAM's verified-subject discovery transaction sets this local scope.
-- Tenant writes remain governed by the existing tenant_isolation policy.
CREATE POLICY iam_subject_role_discovery ON public.iam_members
 FOR SELECT TO hms_app
 USING (subject = nullif(current_setting('app.iam_discovery_subject',true),''));

CREATE INDEX iam_members_subject_tenant_idx ON public.iam_members(subject,tenant_id);
