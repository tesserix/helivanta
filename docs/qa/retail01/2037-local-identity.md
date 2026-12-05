# Story #2037 — local identity configuration acceptance

Implementation: #2038 (`06b59dac`). Parent: #1989. Matrix: #2011 (RET01-01/03).
This is the acceptance/evidence layer in this story's native GitHub stack.

## Reproduced behavior and correction

Make exported the canonical development identity master key to its own Compose
call, but the launcher's later direct Compose children lacked that setting.
Zitadel was recreated with an empty key and entered a crash loop. The launcher
now obtains the effective exported value from the existing Makefile through a
bounded supplemental stdin makefile and injects it privately into every Compose
child environment. The helper supports macOS GNU Make 3.81, validates exactly
32 bytes, retains significant spaces and emits a sanitized configuration error.
It does not duplicate, print or rotate the key.

## Evidence actually obtained

`node --test scripts/lib/local-master-key.test.mjs scripts/local-compose.test.mjs`:
8 passed. Tests cover canonical Make resolution, override/space preservation,
invalid source behavior and child Compose environment configuration. All #2038
hosted checks completed without failures (18 success, 1 skipped).

The real localhost stack subsequently passed fresh independent signup, isolated
verification email, password setup, MFA, versioned business profile, named outlet,
no access before explicit grant, logout denial and native personal re-login.
The extended native baseline passed 2 tests (2.0m) against application `00252276`
with this launcher overlay. After common-helper extraction and a local VM
restart, it passed again (2 tests, 2.1m). No successful identity/business response
was intercepted. All records use labelled TEST data and .invalid contacts.

## Remaining boundaries

A later evidence run observed a Sign in click remain on the signed-out page;
it is retained as intermittent behavior, not erased by passing runs. The subsequent
[reviewer execution journal](reviewer-20261205/README.md) records native recipient
setup, MFA and provisional reviewer bootstrap. Production identity, professional
policy and broad release acceptance remain unproved.
One other attempt failed because the task VM stopped; it was not counted as a
pass. Private logs, keys and recipient credentials remain outside Git.

No production configuration or policy was changed. This docs-only follow-up was
checked against the implementation and retained test results; no new application
test was required for the text change.
