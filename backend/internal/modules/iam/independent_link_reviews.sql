SET LOCAL lock_timeout='5s';
SET LOCAL statement_timeout='60s';
ALTER TABLE iam_login_link_reviews DROP CONSTRAINT iam_login_link_reviews_employer_kind_check;
ALTER TABLE iam_login_link_reviews ADD CONSTRAINT iam_login_link_reviews_employer_kind_check CHECK(employer_kind IN('hospital','pharmacy','supplier'));
