SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';

-- #1948 slice 3, ADR-0044 ORG-D7 amendment: a sole owner's provisional account
-- link enters this queue in the link's own transaction. Every current owner and
-- the governance auditor can read it; nobody edits or deletes it. The link's
-- current state stays with Workforce, its owner; this is the notice, not a copy.
CREATE TABLE iam_login_link_reviews (
 tenant_id uuid NOT NULL,
 id uuid NOT NULL CHECK(substring(id::text,15,1)='7'),
 employer_kind text NOT NULL CHECK(employer_kind='hospital'),
 employer_id uuid NOT NULL,
 staff_id uuid NOT NULL,
 link_id uuid NOT NULL CHECK(substring(link_id::text,15,1)='7'),
 proposer_subject text NOT NULL CHECK(length(proposer_subject) BETWEEN 1 AND 200),
 account_subject text NOT NULL CHECK(length(account_subject) BETWEEN 1 AND 200 AND account_subject<>proposer_subject),
 owner_count bigint NOT NULL CHECK(owner_count=1),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id),
 UNIQUE(tenant_id,employer_id,link_id)
);
CREATE INDEX iam_login_link_reviews_page ON iam_login_link_reviews(tenant_id,created_at DESC,id DESC);
ALTER TABLE iam_login_link_reviews ENABLE ROW LEVEL SECURITY;
ALTER TABLE iam_login_link_reviews FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON iam_login_link_reviews
 USING(hms_tenant_visible(tenant_id) AND (iam_governance_owner(tenant_id) OR iam_governance_auditor_context(tenant_id)))
 WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid AND iam_governance_owner(tenant_id));
-- Every IAM tenant table carries the Staff-selection purpose fence; the
-- capture below re-seals its policy inventory with this table included.
CREATE POLICY assignment_target_purpose ON iam_login_link_reviews AS RESTRICTIVE FOR ALL
 USING(NULLIF(current_setting('app.iam_staff_selection',true),'') IS NULL)
 WITH CHECK(NULLIF(current_setting('app.iam_staff_selection',true),'') IS NULL);
CREATE POLICY assignment_target_delete ON iam_login_link_reviews AS RESTRICTIVE FOR DELETE
 USING(NULLIF(current_setting('app.iam_staff_selection',true),'') IS NULL);

-- The second-person rule is not relaxed here: an entry exists only for the one
-- current owner's own proposal for someone else, and it records that review is
-- still owed. Owner removal and this insert both take the owner-count gate.
CREATE FUNCTION iam_login_link_review_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock_shared(hashtextextended('iam.governance_owners:'||NEW.tenant_id::text,0));
 IF current_setting('app.iam_governance_command',true) IS DISTINCT FROM 'provisional_link'
 OR NEW.proposer_subject IS DISTINCT FROM NULLIF(current_setting('app.actor_subject',true),'')
 OR (SELECT count(*) FROM iam_members WHERE tenant_id=NEW.tenant_id AND role_key='tenant_admin')<>1
 OR NOT EXISTS(SELECT 1 FROM iam_members WHERE tenant_id=NEW.tenant_id AND subject=NEW.proposer_subject AND role_key='tenant_admin') THEN
  RAISE EXCEPTION 'a provisional account link needs the sole current owner' USING ERRCODE='23514',CONSTRAINT='iam_login_link_review_sole_owner';
 END IF;
 NEW.created_at:=clock_timestamp();
 RETURN NEW;
END $$;
CREATE TRIGGER iam_login_link_review_guard BEFORE INSERT ON iam_login_link_reviews
 FOR EACH ROW EXECUTE FUNCTION iam_login_link_review_guard();
CREATE TRIGGER iam_login_link_reviews_preserve BEFORE UPDATE OR DELETE OR TRUNCATE ON iam_login_link_reviews
 FOR EACH STATEMENT EXECUTE FUNCTION iam_membership_preserve();
SELECT iam_staff_selection_capture_integrity();
