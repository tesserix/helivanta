# Native security-key cutover

This procedure supports [the accepted native-key design](../superpowers/specs/2026-11-27-native-security-key-design.md)
and [ADR-0069](../adr/0069-explicit-native-security-key-continuation.md).
The inventory is read-only. A successful inventory does not authorize credential
removal, finish the cutover or supersede the hosted continuation.

## Inventory evidence

Use an approved production operator and existing read credentials. Verify the
target database and configured Zitadel issuer before reading. The database role
must be authorized to read **all** `iam_members` rows despite forced RLS, and all
`iam_security_keys` rows. A tenant-filtered export cannot establish the global
zero gate. Do not grant privileges or disable RLS to run this procedure.

Create a private directory outside the repository, set `umask 077`, and enter
that directory. Keep both exports, the report and any diagnostics there under
the approved operational retention policy. Do not upload identities, key IDs,
PATs or connection credentials to GitHub, public artifacts or application logs.
Use an existing approved `PGSERVICE` profile with authenticated TLS and its
normal protected credential source; do not put connection URLs or passwords in
command arguments. Disable shell tracing.

Run the following through `psql -X -qAt -v ON_ERROR_STOP=1` using that profile.
Both exports must come from this same repeatable-read snapshot. Use new output
files for every attempt; discard incomplete evidence after an error.

```sql
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout = '60s';
SET LOCAL lock_timeout = '5s';
\o members.txt
SELECT DISTINCT subject FROM iam_members ORDER BY 1;
\o registered.csv
SELECT subject || ',' || key_id FROM iam_security_keys ORDER BY subject, key_id;
\o
COMMIT;
```

Confirm a successful transaction and authorized global visibility before using
the files. The registry file is an unquoted two-field export: verify that the
stored native subject/key IDs have no commas or line breaks. The script refuses
malformed rows. An empty member export is refused, rather than called zero.

With Node 24, run the script by its absolute checkout path, passing the two
private files. Supply `ZITADEL_ISSUER` as the exact configured HTTPS issuer and
`ZITADEL_PAT` through the existing approved secret-delivery mechanism. The PAT
needs read access to every listed native identity and its authentication
factors; do not create broader access for this run. Redirect stdout and stderr
to private evidence files and retain the exit status.

```text
node /absolute/checkout/scripts/security-key-inventory.mjs members.txt registered.csv
```

The script resolves each user's native resource owner before searching factors
in that organisation. Only READY U2F factors missing from the Helivanta registry
count as legacy. It refuses redirects and malformed factor responses. Zitadel
v4.19.5 omits the repeated result for an empty list, so `{}` is valid; its
authentication-factor response has no pagination metadata. See the pinned
[handler](https://github.com/zitadel/zitadel/blob/v4.19.5/internal/api/grpc/management/user.go)
and [factor schema](https://github.com/zitadel/zitadel/blob/v4.19.5/proto/zitadel/user.proto).

- Exit 1: incomplete or unreadable inventory; no zero claim is valid.
- Exit 2: legacy keys remain; retain the continuation.
- Exit 0: no legacy keys found for the exported subjects at scan time.

Reconcile every identity reported missing from Zitadel and establish that the
exports cover the intended production population before accepting exit 0.
Record only counts, commit, timestamps, target and the protected evidence
reference in release review. Database and native reads are not one atomic
snapshot; repeat the complete inventory during the approved change window after
all moves and before removing the continuation.

## Credential moves and remaining gates

The accepted owner path requires a Tesserix operator to remove each legacy owner
key through Zitadel and record that removal in **Helivanta's audit trail**. The
owner then enrolls a Helivanta RP key. Obtain approval naming the credential move
and hand physical enrollment to its owner. The current ordinary Staff reset removes
TOTP and security keys, forgets pre-fence registry entries only after confirmed
native removal, and admits a newly enrolled factor. It deliberately refuses owner
and administrator targets and requires current reviewed Staff authority. Never
change roles or employment to bypass those restrictions. See the existing
[Staff recovery procedure](account-recovery.md#staff-authenticator-recovery-controls--candidate).

An operator audit-write entrypoint for the owner move has not been verified.
The design's proposed “My account” key-management page is not an implemented
operator procedure. Until supported audit recording and enrollment/recovery
paths are verified, **stop before owner credential removal**. Do not insert audit
rows manually or invent a credential-delete endpoint.

Removal of the hosted continuation additionally requires the completed moves,
a fresh accepted zero inventory, the design's backend and shell guards, hosted
checks and an approved signed rollout. This runbook records no production zero
count and authorizes no live credential mutation or continuation deletion.
