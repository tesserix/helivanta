# Catalogue source admission and clock ownership

Broad main CI47868596876 found the unapproved0088 chunk trigger calculating
Drug Master's India effective date inside Pharmacy. The original
`TestOnlyTheBlockRuleReadsSafetyIncidents` checks both single-reader and clock
ownership; its fixed-zone assertion identified that trigger. No test exception,
clock substitution or weakened assertion is used to fix the regression.

The retained `WithCatalogueSnapshot` callback remains the only source of current
publication counters, effective date and fingerprint. Before inserting a new
chunk, the consuming transaction binds that exact stamp in LOCAL internal
`app.pharmacy_catalogue_source_snapshot` metadata. The SQL trigger requires its
stored source metadata to equal the complete binding. Missing/mismatched binding
refuses admission. Existing original actor, exact outlet, transaction ID, row
window, proposal/source generation, first-chunk snapshot, immutable rows and
complete-count constraints remain unchanged. New chunks across an owner day or
publication change still fail through the retained source and snapshot comparison;
exact original receipts remain recoverable history.

This setting carries trusted server admission context within the existing owner
frame; it is not a browser input, credential, professional decision or
cryptographic attestation. Current identity/outlet authority and owner callbacks
remain mandatory. No route, wire model, role, provider value or production policy
changes. Only the still-unapproved/unapplied0088 candidate is amended.

RED47876112859 on96b4f637 reproduced the existing clock assertion and both new
SQL cases: missing and mismatched source admission were accepted before controlled
rollback. The positive100-row control passed actual deferred completion; absent,
misordered and fabricated outcomes remained refused. Negative controls always
roll back, including unexpected acceptance, so they do not poison later cases.

Candidate c29bf579 is under hosted owner and5000-row identity-budget validation
in47877252384 and47877259951. Scoped lint passed; overall success is not yet
claimed. Hosted contract generation/check produced only the new0088 digest;
its expected clean-tree failure was resolved by copying the artifact byte-for-byte.
README/events are unchanged. Release-route parity and inventory regeneration pass
1417 surfaces/1246 unclassified, with no new authority classification or acceptance.

No local Go build/test, application, database or container ran. Current exact
owner/SQL/seal results and timing still need inspection. Browser orchestration,
full normalization/review/sign-off/effects/reconciliation, licensed/qualified
content, migration approval/application and Domains01/02 remain incomplete.
