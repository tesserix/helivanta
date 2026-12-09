# Release capability admission

AWS development selects the product-owned PostgreSQL provider with
`HELIVANTA_RELEASE_PROVIDER=database` and
`HELIVANTA_RELEASE_ENVIRONMENT=development`. Its metadata schema and authenticated
operator workflow are documented in [the database release policy](../../infra/aws/application/release/README.md).
That schema is initialized on development with every capability disabled. Its app credential is read-only; changes
use version/command-bound immutable operator receipts. Database mode needs no
GrowthBook service or key, uses request-driven bounded refresh for Lambda and
retains the canonical eligibility/dependency/pilot and v1 account-snapshot rules.
The GrowthBook instructions below describe the still-running GKE deployment;
they do not configure the AWS target.

For operator instructions, dependency order, command recovery and chart-driven
provisioning, see [Manage Helivanta feature flags](../runbooks/feature-flags.md).

Foundation implementation for #1728; production activation requires the deployment gates below.
The platform owns release availability. IAM and each product retain membership,
permission, professional and object-scope authority. A released flag grants none
of those authorities (ORG-AC and ORG-AU controls remain unchanged).

Canonical source: `contracts/release-capabilities.json`. Run
`node scripts/generate-release-capabilities.mjs` and its `--check` mode to
regenerate/verify Go and Zod outputs and registered route/page coverage. CI also
runs `node --test scripts/release-capabilities.test.mjs`.

| Global API read                              | Requirements                                                                         | Response                                                                                    |
| -------------------------------------------- | ------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------- |
| `GET /api/v1/auth/release-capabilities`      | Anonymous, shared IP rate limit, no query/body                                       | Policy version, issued/expiry instants, onboarding boolean only                             |
| `GET /api/v1/workspace/release-capabilities` | Verified session/current membership; exact expected tenant and subject preconditions | Same timestamps plus verified tenant/subject and every known capability's effective boolean |

Both reads return `Cache-Control: no-store` (private for the account read).
Unknown keys, bad policy versions, invalid lifetimes, mismatched accounts and
missing dependencies are refused by the browser. Lifetimes cannot exceed 60
seconds. The account-bound request validates the account again after the read;
the query key includes tenant and subject. Switching accounts closes business
content immediately. No provider SDK/management credential reaches the browser.

New API commands intersect local GrowthBook evaluation, the compiled eligible
set and dependency closure with existing authorization. Explicit off is 404;
unknown/unloaded/expired provider state is 503. A reviewed optional pilot is a
separate compiled designation (`pilot_eligible: true`) while global eligibility
stays false. It additionally requires an operator-mounted, bounded tenant policy
and absolute expiry through `RELEASE_PILOT_POLICY_FILE`. The authenticated tenant,
not caller headers, supplies the target. Provider flags and dependency closure
remain mandatory. An absent or expired pilot policy releases nothing; normal
released capabilities remain available. Pilot snapshots cannot outlive the
policy deadline. Expiry closes admission to new work; it does not cancel an
already admitted command or erase its history. The public response and
account-bound v1 wire models are unchanged. See the
[scoped-pilot design and activation procedure](../design/1689-qa-retail-pilot.md). Unknown route classification
refuses startup. Evaluation performs no network request in the admission path.
Provider refresh is bounded, redirects are refused, and provider errors never
extend an old snapshot's expiry. Retained baseline authentication, verification,
password setup, session recovery and tenant security keep their existing checks.

Navigation, dashboard cards, connected-workspace links and bookmarked workspace
pages use the same canonical page mapping. Unavailable children are not mounted,
so their effects and business API queries do not run. R1 pharmacy navigation is
Staff source plus Outlets & access; Receiving belongs to supplier collaboration.
Scheduling, payroll, stock, sales, receiving and other later groups stay dark.
New signup is gated independently of already-issued verification/password work.

Production requires `GROWTHBOOK_API_URL` and a mounted namespace-scoped reader
file at `GROWTHBOOK_SDK_KEY_FILE`. The reader must select a dedicated Helivanta
project/environment with only `helivanta.release.*` keys. Store it in OpenBao
and deliver it using the namespace's ESO identity. Missing configuration refuses
startup. The explicit local synthetic-identity fixture is allowed only for the
existing dev issuer/environment; it cannot substitute for production wiring.

Production-only owner callbacks are explicitly listed in `internal_routes` as
baseline and may be absent when their integration is disabled. They retain their
existing workload identity, audience and owner authorization checks and are not
published as browser APIs. Unknown internal callbacks still fail startup; every
normal registered API remains required. This keeps current-authority checks and
accepted onboarding continuations available independently of release flags.

## Remaining activation gates

Nested Staff posting drafts, setup department mappings and assignment families
use canonical panel mappings. Assignment creation and approval evaluate the
owner-resolved template family on the server; unknown families fail closed.
Idempotent command replay, rejection, withdrawal and authorized history remain
available under existing IAM checks. Native and legacy Staff choices hide
unreleased families and do not fetch their catalogues. Physical operating
access belongs to the later supplier collaboration capability.

The provider is a dedicated Helivanta installation, organization and sole project
using its standard production environment. OpenBao/ESO reader availability,
actual SDK payload, live on/off/outage acceptance, database authorization
acceptance and version-bound release approval remain deployment gates. Existing
hospital, account and MFA authority are unchanged.
See the [delivery plan](../superpowers/plans/2026-11-16-first-release-capabilities.md).

## Staff release controls

All keys below use the `helivanta.release.` prefix in the dedicated Helivanta
GrowthBook project, production environment. The canonical capability definitions,
dependencies, API classifications, pages and nested panels remain in
`contracts/release-capabilities.json`; this table describes the current release.

| Flag suffix              | Production | Staff scope                                                                        |
| ------------------------ | ---------- | ---------------------------------------------------------------------------------- |
| `team_accounts`          | On         | Tenant accounts, invitations and permission-assignment workflows                   |
| `staff_core`             | On         | Staff records, person/employment reviews, reviewed login links and credentials     |
| `department_teams`       | On         | Department structure, team membership and posting preparation/review               |
| `pharmacy_staff`         | On         | Pharmacy employer staff, account links and required credential/employment evidence |
| `workforce_scheduling`   | Off        | Attendance, shifts, rosters, leave, overtime and duty exchanges                    |
| `workforce_payroll`      | Off        | Benefits and payroll setup                                                         |
| `workforce_advanced`     | Off        | Advanced workforce tools, including credential reminders and reminder policy       |
| `supplier_collaboration` | Off        | Supplier staff, partner teams and supplier operating-access workflows              |

`onboarding` and `pharmacy_setup` also remain on as agreed release prerequisites;
this Staff configuration does not expand the pharmacy stock or financial release.
Core Staff depends on team accounts. Department teams depend on core Staff.
Pharmacy Staff depends on both core Staff and pharmacy setup. Disabling a
prerequisite closes its dependent UI and APIs after the bounded snapshot lifetime;
it does not grant/revoke IAM assignments or delete Staff history.

Credential reminders use `workforce_advanced` for both the Staff page and all eight
hospital/pharmacy policy, list and acknowledgement API declarations. Core
credential reads remain available under their existing Staff capability and
authorization checks. The release middleware blocks the reminder handlers even
if a provider rule mistakenly enables the advanced flag: its compiled eligibility
is still false. Future activation requires a reviewed eligibility change, the
applicable employer/department authorization, and UI/API acceptance evidence.

The desired production values are provisioned through the owning infrastructure
repository's `charts/thirdparty/growthbook/files/helivanta-release.json`. The
provisioner refuses conflicting existing rules rather than silently overwriting
an operator's configuration. Never use a flag as proof of tenant membership,
employment, professional authority or access to another tenant's staff. Provider
credentials stay on the server; browsers receive only account-bound capability
snapshots with a maximum 60-second lifetime.


## Identity preparation policy revision

Policy `2026-12-08.pharmacy-catalogue-identity.v1` adds
`pharmacy_catalogue_identity`, depending on `pharmacy_catalogue_proposals`, for
private preparation, chunk processing/recovery, progress/rows and the retained
identity panel. Both `eligible` and `pilot_eligible` remain false. It is not import
approval, clinical qualification or stock authority. Source availability, actor,
permission and resource checks remain independent of capability availability.

A normal service cannot release it through provider values, even when all flags
are true. The existing guarded `DevelopmentFixture` can enable its explicit named
key for the signed, synthetic built-browser/real-API test. The global unreleased
marker and unrelated catalogue/stock capabilities remain closed. This fixture is
not production availability or live sign-in/qualified-content acceptance.

The strict snapshot set grows from28 to29 keys, so the canonical policy epoch is
revised explicitly. API and shell builds must use the same policy revision;
old/unknown-policy snapshots continue to fail closed. Plan a coordinated API/shell
rollout and client reload under the feature-flag runbook; no live deployment or
provider desired-value change is part of this source revision. An absent new
disabled flag must not interrupt the previously released proposal MVP.
