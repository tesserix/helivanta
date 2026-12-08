# Helivanta on AWS: cells, hosting tiers and cross-cell flows

Issue: #2105. Status: proposed design, nothing implemented. Amends the
[AWS development migration design](2026-12-08-aws-development-migration.md),
which assumed exactly one Helivanta deployment.

## Intent

Helivanta is a service Tesserix operates, not software it sells. Most customers
(independent pharmacies, small apps, most hospitals) share one deployment.
Some hospitals and groups will require physical separation as a procurement
condition (#27, #249). We want to be **ready** to offer that without redesign,
while building only what the shared tier needs today.

A **cell** is one complete Helivanta built by one Terraform module in one AWS
account: network, database, keys, private file storage, runtime, queues and
workflows. The shared tier is a cell holding many tenants; a dedicated hospital
is a cell holding one.

## Goals

1. Helivanta production runs in its own AWS account, separate from Mark8ly and
   other products, as the shared India cell.
2. Every cell is built from the same module with explicit inputs (account ID,
   cell name, VPC CIDR, hostnames). A new dedicated cell is new inputs plus an
   account entry, not new code.
3. Nothing in application or infrastructure code assumes a single Helivanta:
   no hard-coded hosts, account IDs, global queue names or global singletons.
4. Cross-tenant flows are built so the other tenant may live in another cell.
5. One release version across all cells, operated by Tesserix.

## Non-goals (first slice)

- Building any dedicated cell.
- Building the tenant directory/router, the cross-cell event bus, the consent
  service or the central push sender. (Central sign-in pools are the exception,
  see D10.)
  They are designed here and built when the patient app (#11) or the first
  dedicated hospital needs them.
- Moving a live hospital from shared to dedicated (#28's zero-downtime move).
- Non-India countries (design-only, see "Residency").
- Break-glass emergency access, family/caregiver (proxy) access,
  patient-initiated sharing, ABDM integration itself (#267), hospital-owned
  staff identity providers, credentialing, locum/agency staffing.

## Anti-goals

- A "dedicated" offer that is only a separate database behind shared compute,
  admins and keys. Security reviews see through it.
- Any network or database path between cells (VPC peering, Transit Gateway for
  app traffic, cross-cell table access, shared replicas).
- Per-hospital code versions, long-lived customer branches or customer-specific
  builds.
- Clinical data stored in the central layer.
- Revealing to a requesting clinician which other hospitals a patient visited.

## Decisions (user, 2026-12-08)

| # | Decision |
|---|---|
| D1 | Small independent apps (pharmacy and similar) are always shared. Hospitals choose shared or dedicated. |
| D2 | Dedicated means a separate cell in its own AWS account. This replaces the GKE CloudNativePG dedicated-database approach in #27 / #28. |
| D3 | A cell is also the data-residency unit for #461 / #572. Helivanta is India-only today. |
| D4 | Tesserix owns upgrades and features; customers do not choose versions. |
| D5 | Cross-cell clinical record access requires patient approval; the patient chooses view-only or allow-copies. |
| D6 | Align the consent record with ABDM's consent artefact so one object serves both, if feasible (#467, #62). |
| D7 | Verify doctors against the national professional registry where its APIs prove reliable enough. |
| D8 | Track under one epic (#2105) linking existing issues rather than duplicating them. |
| D9 | AWS production is a **fresh start**: no tenant data, OpenBao ciphertext or GCS objects are copied from GKE production. Customers are onboarded on AWS; GKE production is retired per the shared playbook's removal phase after AWS production is accepted. |
| D10 | Staff and patient sign-in pools live in the platform account from the first production deployment, even with one cell, so no user ever re-enrols when more cells arrive. |
| D11 | Production budget and availability target are **not decided**. The cell module takes availability as an input (single-AZ or Multi-AZ database, NAT per AZ); no production cell is applied until this is decided. |
| D12 | The workspace app stays one Next.js app (`apps/shell`, on Lambda via OpenNext). No static-SPA rewrite and no micro-frontends (#933 consolidated the zone apps; `e2e/tests/navigation.spec.ts` enforces no reload between zones). |
| D13 | The public marketing site moves to a separate, fully static app in the monorepo, hosted on S3 and CloudFront in the platform account. |

Everything else below marked *(call)* is the designer's recommendation, open
to change by the user.

## Topology

| | Development | Production, shared (default) | Dedicated hospital |
|---|---|---|---|
| AWS account | shared `development` (existing) | new Helivanta production account *(call)* | one per customer |
| VPC | foundation-owned shared dev VPC (existing) | own VPC, non-overlapping /16 | own VPC, non-overlapping /16 |
| Postgres | shared dev RDS, Helivanta logical DB (existing decision) | Helivanta-only instance | customer-only instance |
| KMS, S3, queues, workflows, runtime | Helivanta's | Helivanta's | the customer's |
| Isolation between tenants | app: forced RLS, tenant and resource scope | app | app plus account boundary |

*(call)* Helivanta production does not use the foundation's shared prod
Postgres in `aws-foundation/shared/prod` (commit `55f3a69`), because it holds
health data and its outages, maintenance, admin access and audit scope should
not be shared with Mark8ly. The shared WAF may be reused if its rules and
logging are per-cell. Confirm with the foundation owner before applying.

Accounts are created through `aws-foundation` `org/` (`var.accounts`), and the
deploy role through `accounts/`. *(call)* `aws-foundation` also owns each account's VPC, NAT and endpoints
(today's pattern), publishing IDs through SSM; the cell module reads them and
never creates a network. "New inputs" therefore means an account entry, a network
entry and a cell-module run. The CIDR register does not exist yet
(`accounts/main.tf` hard-codes `10.10`/`10.20`); creating it is foundation work. `aws-foundation` keeps a CIDR register for all
accounts so later private links (PrivateLink, a hospital VPN) remain possible.
Account and cell names follow `helivanta-<country>-<cell>-<stage>`, for example
`helivanta-in-shared-prod` *(call)*.

### Cell module boundary

`infra/aws/` becomes a cell module with three states per cell, matching the
existing teardown boundaries: bootstrap, platform/data, runtime. State keys
include the cell name. Development keeps the shared dev RDS exception; every
other cell owns its database. Tests reject a wrong account, a CIDR overlapping
the register, public subnets for data, and unencrypted storage — extending the
existing mocked-provider tests.

## Web frontends

Why D12: the shell depends on a server runtime: `middleware.ts` issues a
per-request CSP nonce (#1113) and gates on the session cookie; it has route
handlers (`api/client-errors`, `api/csp-report`, `api/emergency/access`,
`logout`, documentation downloads); and many routes are dynamic per record.
A static SPA would need a hash-based CSP, those routes moved into Global API
and the routing reworked, to save a few dollars a month (estimate) at current
traffic. Database and NAT dominate the bill.

D13, marketing site *(calls marked)*:

- New app `apps/site` *(call: name)* sharing `packages/ui` and the one palette
  (#1255, #542); static export only, no server runtime, no session.
- Moves the public landing, chapters and roadmap pages. Login, signup,
  password recovery, emergency information and anything reading a session stay
  in the shell.
- Static hosting needs a hash-based CSP (no per-request nonce); the site's CSP
  has its own test equivalent to `e2e/tests/csp.spec.ts` *(call)*.
- Old public URLs on the app host redirect permanently to the site so search
  ranking carries over; sitemap and canonical URLs point at the site.
- Hostnames are open: apex `helivanta.app` for the site with the app on a
  subdomain is the likely shape *(call, to confirm with whoever owns DNS)*.
- Analytics (PostHog, #1961) follow the pages they measure.

## Releases across cells

*(call)* One signed image and one release version. The release pipeline deploys
to the shared cell first, runs health and smoke checks, then each dedicated cell
in turn. A failing cell halts the rollout; later cells stay on the previous
version until the fix ships. Migrations run per cell inside that cell's deploy
step and remain append-only and backward compatible (existing rule), so a cell
one version behind keeps working. Flag definitions are global; whether a flag is
on stays per tenant (existing release-capability model). An operator view shows
each cell's version, health and alarms so cells cannot drift unnoticed.

*(call)* While only the shared cell exists, the current single-environment release
flow is adapted to deploy it; the sequential multi-cell rollout and the operator
view are built in the first dedicated-cell slice.

## Cross-cell communication

```mermaid
flowchart LR
  subgraph Platform account
    Dir[Tenant directory]
    Bus[Cross-cell event bus]
    PID[Patient identity and links]
    SID[Staff identity and links]
    Consent[Consent records]
    Push[Push sender]
    Router[Edge router]
  end
  subgraph Shared cell
    S[Helivanta]
  end
  subgraph Dedicated cell
    D[Helivanta]
  end
  S -- minimal events --> Bus -- relationship-gated --> D
  D -- signed, consent-checked API read --> S
  Router --> S
  Router --> D
  Router --> Dir
```

*(call)*
1. **Events** say something happened: IDs and change type only, no clinical
   detail. Published to the central bus; delivered only to cells whose tenants
   have an active relationship with the sender.
2. **API reads** carry the data. The receiving cell calls the owning cell's API
   with its own AWS identity (SigV4) plus the acting user's identity. The owner
   checks relationship, consent and scope on every request and records the
   disclosure in its own audit.
3. **Relationship gate.** A dedicated hospital's data leaves its cell only via
   relationships it configured (this pharmacy, this lab), each revocable.
4. Transport is HTTPS with SigV4; PrivateLink if a flow must stay private.

**Rule adopted now:** treat every cross-tenant flow (pharmacy affiliation,
shared shipments, referrals) as if the other tenant may be in another cell —
events and authorised API reads, never shared-table access. *(call)* New flows
follow it immediately. Existing flows are inventoried under #2105 and fixed
before the first dedicated cell goes live, not before the shared prod cell (all
tenants still share one cell there).

## Central layer (platform account)

Holds identity, links and routing only; never clinical data.

- **Tenant directory:** tenant → cell. Read by the edge router.
- **Edge router:** one public API host for apps (e.g. `api.helivanta.app`).
  Routes per request using the directory; apps never know cell addresses, so a
  tenant can move cells without an app update.
- **Patient identity** (#35, #36, #37): one sign-in (phone OTP), plus links
  "this login = patient record X at hospital Y in cell Z". A link is created only
  after the hospital verifies the patient (OTP to the number on file, desk QR,
  later ABHA). Separate pool from staff.
- **Staff identity**: one sign-in with mandatory MFA, plus employment links. The
  person's verified professional registration lives here (D7); clinical
  privileges stay in each hospital's cell (#39, #1374).
- **Consent records** (D5, D6).
- **Push sender**: cells hand it minimal notifications ("new report from
  Hospital Y"); content is fetched in-app from the owning cell.

Each cell authorises independently: it validates the central token **and** its
own link/employment record. It never trusts the app, router or central claim
alone. If central status (staff suspension, consent) cannot be confirmed, the
cell denies the clinical action or disclosure (fail closed).

## Patient app

One app, one account. Combined views ("all my appointments") fan out through the
router to each linked cell; an unreachable cell shows that hospital as
unavailable, never empty. Dedicated hospitals' clinical data travels only from
their cell to the verified patient's device.

## Doctors across hospitals

One staff sign-in; the doctor works in one hospital at a time via the tenant
picker, and the session is scoped to that hospital's cell. Patients of hospital
A never appear while working at B except through consent (below). Ending
employment removes one link; disabling the central account (licence suspended,
security) broadcasts revocation to every linked cell. Each action is audited in
the cell where it happened, against the central person ID.

Open: whether doctors need a combined own-schedule view across hospitals.

## Consented cross-cell record access

1. A doctor at hospital B, working on B's patient, requests earlier records:
   record types, purpose, clinical date range, access duration.
2. The request goes to the patient's app. The **patient** picks which linked
   hospitals to share from. The doctor never learns other hospitals exist
   unless the patient shares from them.
3. Approval creates a consent record: requester (doctor + hospital B), source
   hospital, types, purpose, date range, expiry, and access mode **view-only**
   or **allow copies**. The patient can revoke at any time.
4. Before approving "allow copies", the app states that revocation stops new
   access but copies already kept remain in B's record.
5. Cell B reads from cell A with the consent ID. Cell A checks consent status
   with the central consent service on each read (deny if unreachable), the
   doctor's current employment at B, and scope; then records the disclosure.
6. With allow-copies, the doctor imports only documents actually used. A copy is
   a read-only external document in B's record, labelled with source hospital,
   date, consent ID and a content fingerprint. A remains the owner; the copy is
   never a second master.
7. With view-only, B still records the viewed document reference and
   fingerprint (not content); the doctor's note records what informed care.
8. The patient sees an access log of every view and copy.

D6: model the consent record on ABDM's consent artefact (requester, holders,
purpose, types, date range, validity, access mode) so an ABDM-originated consent
and an internal one are the same object with the same checks and audit. Verify
field mapping against the current ABDM specification before implementing.

## Operating every cell

Each control below is a **cell-module or organisation default**, so a new cell
gets it by construction rather than by checklist. All items are *(call)*.

### Rebuildable-cell proof

The cell module is accepted only after a throwaway second cell is built in the
development account from inputs alone, exercised (sign-in, one tenant, one
event, one workflow), then torn down, with no code change and no effect on the
first cell. Repeat the rehearsal before the first dedicated cell. It doubles as
the test for #812's idempotent, resumable tenant provisioning.

### Backup and disaster recovery (#484)

- Each cell declares its recovery point and recovery time objectives as inputs;
  values are set with D11's availability decision.
- Automated database backups plus point-in-time recovery; versioned S3 with
  object lock (compliance mode) on backup and audit buckets so an account
  administrator cannot delete them.
- Backups copied to a second Indian region (ap-south-2, Hyderabad) under a
  separate key. The org region SCP permits only ap-south-1 today; adding
  ap-south-2 for backup services is a deliberate change in `aws-foundation`.
  Data still never leaves India.
- A restore is rehearsed into a fresh account per cell on a schedule, and the
  measured times are recorded; an untested backup does not count.

### Security baseline

Enabled through the organisation with delegated administration so every
member account inherits it: GuardDuty, Security Hub (AWS Foundational Security
Best Practices standard), AWS Config with a conformance pack, IAM Access
Analyzer, and the existing organisation CloudTrail. Findings route to the
cross-cell alerting below. Evidence from these services answers hospital
security questionnaires for both tiers.

### Log retention (#446)

Security and access logs are retained for at least 180 days within India by
default in every cell, which is the CERT-In retention expectation as currently
understood; verify against the current CERT-In directions before relying on it.
The organisation trail bucket keeps 365 days today. Application logs carry no
patient data beyond identifiers (existing rule), so retention does not widen
disclosure.

### Cost per cell (#825)

Every resource carries `cell`, `tier`, `stage` and `product` tags, enforced by a
tag policy and the module's tests. Each cell account has its own budget and
anomaly alert. Monthly cost per cell is reported so the dedicated tier can be
priced from measured fixed cost and a hospital can be shown its own spend.

### Cross-cell monitoring

Each cell's alarms, Security Hub findings and deployment events forward to one
place (a central account dashboard and Slack, as Mark8ly does). The operator
view from "Releases across cells" shows version, health and open alarms per
cell. An alarm that cannot be delivered is itself an alarm, so a dedicated cell
cannot fail silently.

## Residency

A cell belongs to exactly one country. India today: development and production
cells in ap-south-1. Another country later gets its own shared cell in its
region; patient data never crosses country cells. The central layer must then
either be per-country or hold nothing personal; decided when a second country
is real (#461, #572).

## How this changes the existing plan

The [existing plan](../plans/2026-12-08-aws-development-migration.md) keeps its
slice order *(call)*. Changes:

- Slice 1 and 8: parameterise `infra/aws/` as the cell module (state keys,
  names, CIDR, hostnames, account) before the runtime state exists.
- Slice 2 (authorization) and 4 (Cognito): keep identity verification behind a
  seam that can later accept a central token; no single-deployment assumption.
- Slice 6 (SNS/SQS): queue and topic names are cell-scoped.
- New, after slice 9: platform-account sign-in pools (D10), then the production
  account and shared prod cell, empty at start (D9).
- Slice 4 (Cognito) builds against pools in the platform account for
  production; development may keep a dev-account pool for disposable rebuilds
  *(call)*, with the same token contract.
- Slice 1 and 8 also adopt the operating defaults above (tags, retention,
  backup copy, alarm forwarding); the rebuildable-cell proof gates the cell
  module's acceptance.
- Central layer, cross-cell bus, consent service and dedicated-cell provisioning
  are separate later slices under #2105, triggered by the patient app or the
  first dedicated customer.

## Related issues

Dedicated: #27, #28, #29, #249. Operations: #484, #446, #825. Residency: #461, #572, #669. Provisioning: #13,
#812. Patient: #11, #35, #36, #37. Practitioner: #39, #1374. Consent: #60, #62.
ABDM: #267, #462, #465, #466, #467, #468.

## Open items

| Item | Owner |
|---|---|
| Agreement on D2 / D3 with the owner of #29 and #461 | user |
| Reliability of national registry and ABDM APIs: measure in the ABDM sandbox (#470) before depending on them; define the fallback (manual verification with evidence) | to design |
| Medical-record retention rules for consented copies: qualified review against current Indian requirements | user |
| Production budget and availability target (D11); fresh synthetic vs approved existing-data copy for development | user |
| Which GKE production tenants, if any, need onboarding help and a notice before GKE retirement (D9) | user |
| Cost of a dedicated cell's fixed floor (database with standby, NAT, runtime) before the tier is priced | to quote |
| Whether Helivanta prod may use the foundation's shared WAF | foundation owner |
| Doctors' combined schedule view | user |
| Hostnames for the static site versus the app (D13) | user |
| Adding ap-south-2 to the region SCP for backup copies | foundation owner |
| CERT-In log-retention requirement verified against current directions | to verify |
| `aws-foundation` migration README lists Helivanta as "not started"; correct it there | foundation repo |
