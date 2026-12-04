# Signup in two short steps, organisation details after sign-in

**Issue:** [#1767](https://github.com/tesserix/helivanta/issues/1767), decision D3.
**Decision source:** the umbrella spec was never merged; D3's text is in commit
`9b443488` (`docs/superpowers/specs/2026-11-20-auth-journey-redesign.md`, "D3"),
and the 2026-11-28 audit comment on #1767 lists D3 as the one decision left.
**Follows:** [automated customer onboarding](../../design/automated-customer-onboarding.md)
(business contacts section), [one look (#1255)](../../standards/frontend.md),
[HTTP contracts](../../api/http-contract.md), [schema ownership](../../api/schemas.md),
[feature flags runbook](../../runbooks/feature-flags.md).
**Source reviewed:** helivanta `4c4000a4`, onboarding-service `6467640`.

## Problem

`apps/shell/app/signup/signup-form.tsx` is one long form. Before the owner has an
account it asks for the organisation name and type, the organisation phone and
email, a full head-office address, a main-branch name, a same-address checkbox,
an optional second address, and then the owner's name and email. The state is
not asked for itself. The form copies it from the head-office address on submit
(`form.setValue("stateCode", profile.headOffice.stateCode)`).

D3 decided:

- **Step 1, Your organisation:** name, type (hospital or independent pharmacy), state.
- **Step 2, You:** given name, family name, email.
- Submitting step 2 creates the workspace.
- Contact phone, organisation email, head office and main branch are collected
  after first sign-in, in the existing business profile panel. The dashboard
  prompts for them until they are complete.

The panel cannot do that today. It is read-only, and its empty state says
"Address and contact details were not captured at signup."

## Current state (verified in source)

### How the profile reaches Helivanta

1. The browser posts `customercontract.Signup` to onboarding-service. `Setup.Profile`
   is `*OrganizationProfile` (`json:"profile,omitempty" nullable:"true"`), and the
   generated Zod is `.nullable().optional()`. `Setup.Validate` checks a profile
   only when one is present. It then requires the head-office state and country
   to equal `Setup.StateCode` and `Setup.CountryCode`.
2. onboarding-service keeps the whole input in `customer_signups.input` as durable
   intake. It is the replay and fingerprint source for the receipt.
3. When the identity is ready, `initializeCustomer` (`internal/onboarding/customer.go`)
   sends one `customercontract.Workspace` (which embeds `Setup`, profile included)
   to Helivanta's `POST /customer-workspaces`. Nothing else in onboarding-service
   sends it again.
4. `internal/customeronboarding/workspaces.go` passes the command to the business
   owners:
   - **Workforce** `NewCustomerWorkspaceInitializer` inserts `workforce_hospitals`
     with `onboarding_profile`. The hospital is named after `MainBranch.Name` when
     there is a profile, and after the organisation name when there is not.
   - **Pharmacy** `NewCustomerWorkspaceInitializer` inserts `pharmacy_organizations`
     with `onboarding_profile`. The initial outlet `MAIN` is created only when
     there is a profile.
   - On replay, both initializers compare the stored `onboarding_profile` with the
     command's profile using `reflect.DeepEqual`. A mismatch returns
     `customercontract.ErrInvalid`.
5. The reads are `GET /v1/workforce/hospitals/:hospital/business-profile`
   (`PermHospitalManage` plus `requireStaffAccess(writing=true)`, hospital kind
   only) and `GET /v1/pharmacy/pharmacies/:pharmacy/business-profile`
   (`PermAccessManage` plus `pharmacyVisible(manager)`). Both validate the stored
   JSON, audit `business_profile_read` and return `customercontract.BusinessProfileView{profile}`.
   Their release classifications are `staff_core` and `pharmacy_setup`.

### What onboarding-service does with the profile after signup

Nothing. A grep of `apps/api/internal` finds it only in the stored input and in the
one-shot `Workspace` command.

The identity projection's `Profile` is a different type. It is the person's
`IdentityProfile{DisplayName, Email}`, read from Zitadel. The tenant display name
comes from onboarding-service's `Organization.Name`, the signup organisation name,
not from `OrganizationProfile`. So the umbrella text's claim that "the identity
projection uses the profile … for the tenant display name" is inaccurate. The
correct statement is weaker and still true: nothing downstream reads the
organisation profile.

### Other facts this design relies on

- Helivanta never stores `Setup.StateCode`. Without a profile, the state chosen at
  signup exists only in onboarding-service's intake.
- `apps/shell/components/organization/business-profile.tsx` is mounted:
  - on `/workforce` for a hospital manager holding `workforce.hospital.manage`;
  - on `/pharmacy/setup` for a holder of `pharmacy.access.manage`.

  It fetches only when opened, so that each read is a deliberate, audited
  disclosure.

- The "A WORKSPACE OF YOUR OWN" eyebrow and the static "01 — 02 — 03" list were
  already removed from the auth flow by `40805872` ("strip the task screens to
  one card"). The only remaining "A workspace of your own" is a product-preview
  illustration on the public `/workspace` marketing page, outside the auth flow
  and outside this slice. This slice adds a test so neither comes back to signup.

## Decisions

### 1. The profile after signup is a Helivanta-owned record

**Decision:** the post-sign-in write is a Helivanta update of its own record. It
is not a command to onboarding-service that Helivanta then projects.

**Why:**

- Workforce owns the hospital's profile and PharmaConnect owns the independent
  pharmacy's. The accepted onboarding design says so in its "Business contacts"
  section, and the domain docs agree.
- onboarding-service delivers the profile once, inside the workspace command, and
  never reads it again.
- No onboarding-service API exists to change it, and no consumer projects it back.
- `customer_signups.input` is intake evidence that backs the receipt, its
  fingerprint and replays. It is not a master.
- Sending the write to onboarding-service would turn intake into a second, live
  master. Every edit would then need a new outbound path from onboarding-service
  to Helivanta.

**What it costs:**

- **Intake and current values diverge.** After an edit, onboarding-service's
  retained input still holds the signup-time profile (null for every new
  signup). It must never be read as current. This is recorded in the onboarding
  design.
- **Replay would break if the initial column were edited.** The initializers'
  `DeepEqual` replay check compares against `onboarding_profile`. If that column
  were edited, a workspace replay would fail with `ErrInvalid` and the provisioner
  would retry for ever as `provisioning_unavailable`. That can happen when the
  owner edits during the window between Helivanta's commit and onboarding-service
  recording `ready`. So **`onboarding_profile` becomes immutable intake** and the
  current value is stored beside it (see 2). The cost is a second copy of the
  initial values per owner. It is still one owner: the immutable original and the current value of
  the same record. A trigger enforces the immutability, not a convention.
- **The schema lives in another repository.** The profile's canonical schema stays
  in onboarding-service's `customercontract`, which already hosts the Helivanta
  read view `BusinessProfileView`. The new update input and the version field are
  added there, so this slice needs an onboarding-service PR first and pin bumps in
  `backend/go.mod` and `packages/api/package.json`. Moving the schema into
  Helivanta's `contracts/` is out of scope, because the signup input needs the
  same type.

### 2. Storage and write API

**Migrations** (append-only; the IDs were re-checked against origin/main and open
PRs on 2026-11-30, and must be re-checked at merge, since Codex works pharmacy in
parallel):

- `0124_workforce_business_profiles` adds the current profile as columns on
  `workforce_hospitals`:
  - `business_profile jsonb`, with the same object and 8192-octet `CHECK` as
    `onboarding_profile`;
  - `business_profile_version bigint NOT NULL DEFAULT 0`;
  - a `CHECK` that the profile is null exactly at version 0, and a `CHECK` that
    only a hospital-kind row has a profile;
  - a row trigger that sets the first version on insert (0 or 1), refuses any
    change to `onboarding_profile` (write-once intake), requires every profile
    change to take exactly the next version, and refuses clearing a profile or
    moving the version without it.

  The backfill copies existing intake as version 1. It lifts forced RLS and the
  user triggers for that one owner-run statement, then restores both, and a test
  checks they are back on.

- `0078_pharmacy_business_profiles` creates `pharmacy_business_profiles`, keyed
  `(tenant_id, pharmacy_id)`:
  - `profile jsonb NOT NULL` and `version bigint NOT NULL >= 1`, with a trigger
    forcing 1 on insert and `OLD + 1` on update;
  - a delete/truncate refusal;
  - forced RLS with the `tenant_isolation` policy, and a backfill of one
    version-1 row per organisation with intake;
  - a seal extension that copies 0077 (`barcodes.sql`) step for step: check the
    operating-choice and hospital-stocktake seals, add the same four restrictive
    purpose policies, re-fingerprint `pharmacy_operating_choice_integrity()`, and
    refresh both hospital seals.

  `pharmacy_organizations` already refuses every `UPDATE`, so pharmacy intake
  is already write-once.

Ruling: hospitals keep the current profile in columns, pharmacies in a table.
Why: every `workforce_` tenant table is sealed into the assignment-selection and
operating-selection policy inventories, so a new workforce table would have to
re-fingerprint both seals for data that needs no policy of its own. Columns
change no policy. `pharmacy_organizations` is statement-level immutable, so the
pharmacy profile needs its own table, and pharmacy has a reviewed template for
sealing one. Cost if wrong: a hospital contact edit takes the tenant's
governance-topology lock that every `workforce_hospitals` write takes, and the
two owners store the same contract differently.

**Initializers** write the current profile in the same transaction as the owner
row, when the command carries a profile. The workforce insert sets
`business_profile`, and the trigger makes it version 1. Pharmacy inserts the
version-1 row. Replay keeps comparing `onboarding_profile` only, so an edit made
before the provisioner records `ready` cannot fail a replay. A Go test pins this
(see Tests).

**Contract (onboarding-service `customercontract`):**

- `BusinessProfileView` gains `Version int64 json:"version"`. It is 0 when
  `profile` is null.
- New `BusinessProfileUpdate{Profile OrganizationProfile json:"profile"; ExpectedVersion int64 json:"expectedVersion"}`.
  `Validate` requires `Profile.Validate() == nil` and `ExpectedVersion >= 0`.
  The field names are camelCase to match the rest of the package.
- Run the package's generator to produce `CustomerBusinessProfileUpdateContract`
  and the changed view Zod. Nothing is hand-copied into Helivanta.

**Routes:**

| Route                                                    | Permission                                         | Scope (inside the transaction)                                                         |
| -------------------------------------------------------- | -------------------------------------------------- | -------------------------------------------------------------------------------------- |
| `PUT /v1/workforce/hospitals/:hospital/business-profile` | `PermHospitalManage` (`workforce.hospital.manage`) | `h.transaction` + `requireStaffAccess(writing=true)` + `establishment_kind='hospital'` |
| `PUT /v1/pharmacy/pharmacies/:pharmacy/business-profile` | `PermAccessManage` (`pharmacy.access.manage`)      | `WithTenant` + `pharmacyVisible(p, id, registryManager(c))`                            |

The routes reuse the read permissions. They are correct here: these are the
permissions that already manage the hospital (`PUT /hospitals/:hospital`, access
grants) and the pharmacy (`PUT /pharmacies/:pharmacy`, outlets). Both honour the
optional `X-Helivanta-Expected-Tenant` precondition, set `Cache-Control: no-store`
and use the module's existing error mapping.

**Command semantics:**

1. Decode strictly into `BusinessProfileUpdate`. If `Validate` fails, return
   `400 invalid_request`. Also reject unknown fields. The head-office state is any
   supported state (decision 5).
2. Serialise writers (see step 6). Check scope with the same tenant, id and kind
   filter as the read. No row returns 404, never 403. Cross-tenant is 404 under RLS.
3. Stored profile equal to the submitted one, and `version = expectedVersion`:
   return `200` with the current view. No version bump and no audit row, because
   nothing changed.
4. Stored profile equal to the submitted one, and `version = expectedVersion + 1`:
   return `200` with the current view. This is the replay of an ambiguous timeout
   whose first attempt committed.
5. `version != expectedVersion` otherwise: return `409 conflict`. Nothing is
   written.
6. Otherwise write. For a hospital this is the version-guarded
   `UPDATE workforce_hospitals … WHERE … AND business_profile_version=?`, after
   a `FOR NO KEY UPDATE` read of the row. For a pharmacy it is an `INSERT` at
   version 0 and a version-guarded `UPDATE` otherwise, after a per-pharmacy
   advisory lock. The write must affect exactly one row, and the database
   version trigger backs up the guard. Insert
   `audit_events(action='business_profile_updated', resource_type='workforce_hospital'|'pharmacy_organization', changed_fields=…)`
   in the same transaction, then return `200` with `{profile, version}`.
   `changed_fields` holds only the paths that changed, from the set `contact.phone`,
   `contact.email`, `headOffice`, `mainBranch.name` and `mainBranch.address`.
   Values never enter the audit, the logs or an event. Phone and email are
   commercial personal data.

**The GET handlers** read the current profile. None means `{profile: null, version: 0}`. They keep
validating the stored JSON and keep auditing `business_profile_read`.

**List rows** gain `business_profile_complete: boolean`, set to whether a current
profile exists, on the workforce hospital list (`GET /v1/workforce/hospitals`) and
the pharmacy organisation list (`GET /v1/pharmacy/pharmacies`). Neither row is in a
`contracts/*.json` input: the Go structs (`hospital` in `workforce/handlers.go`,
`pharmacyOrganization` in `pharmacy/registry.go`) and the hand-written SDK types
(`Hospital` in `packages/api/src/workspace.ts`, `PharmacyOrganization` in
`packages/api/src/pharmacy.ts`) are the definitions, so the field is optional in
the SDK types and no generator runs. The field carries no personal data, so the
dashboard learns completeness without an audited profile disclosure on every load.

Both lists also take `?business_profile=missing`, registered through
`platform.QueryListRoute` so a cursor is bound to the filter value (an unfiltered
list keeps unscoped cursors). Workforce restricts it in SQL to hospitals the
subject manages with no profile. Pharmacy restricts it to organisations without a
`pharmacy_business_profiles` row, and only for a registry manager; anyone else
gets an empty page. Keyset paging is unchanged. The dashboard prompt requests six
rows of each, shows at most five cards, and then shows "More hospitals and
pharmacies need organisation details." with "See all". The link follows what is
left over: hospitals (alone or with pharmacies) go to
`/workforce?business_profile=missing`, and pharmacies alone go to
`/pharmacy/setup?business_profile=missing`. When both are left over but the viewer
cannot reach Staff, the link goes to pharmacy setup. Each destination passes the
filter to its list, shows only the rows missing details, opens the details panel,
and keeps its existing permission gate.

**No side effects.** Saving a profile does not rename the hospital: `name`
belongs to `PUT /hospitals/:hospital`, which is versioned and announced. It also
does not create or change a pharmacy outlet. Outlet identity is immutable through
`putOutlet` and carries regulatory review, so a contact edit must not create one.
A pharmacy that signed up without a profile has no outlet and registers its main
outlet in the existing Outlets setup on the same page.

**Release:** add both `PUT` routes to `contracts/release-capabilities.json` with
the capabilities of their `GET` routes (`staff_core` and `pharmacy_setup`), then
regenerate. The panel and the prompt sit on pages that are already classified.
The prompt follows `capabilityForPage(destination)` like `StocktakeWorkShortcut`,
so there is no new flag.

**Access review:** classify the two new routes in
`docs/qa/staff-operational-access-inventory.md` and its JSON. Follow the
2026-11-11 business-profile review, which classified the GETs as
`governance_recovery`. Re-pin the review ledger if the edited files require it.

### 3. Panel edit form and dashboard prompt

**Panel** (`apps/shell/components/organization/business-profile.tsx`):

- Opening the panel still triggers the audited read.
- With `profile: null`, the panel shows the form at once in place of the
  "not captured" sentence.
- With a profile, it shows the details plus an **Edit details** button that opens
  the same form, prefilled. **Cancel** returns to the details without saving.
- The form uses `useZodForm` + `Field`, `noValidate` and inline errors. The schema
  is `CustomerOrganizationProfileContract`, extended only with field messages
  (see section 7, Copy).
- `AddressFields` and the same-address checkbox move out of `signup-form.tsx` into
  this component. Signup no longer uses them, so this is a move, not a shared
  extraction. Prefixes become `headOffice` and `mainBranch.address`, and ids get a
  `business-profile-` prefix.
- On submit with the checkbox ticked, the head-office address is copied into
  `mainBranch.address`, as signup does today.
- Saving goes through `useApiMutation`:
  `PUT … {profile, expectedVersion: view.version}` with the expected-tenant header.
  - **Success:** a sonner toast, set the query data to the response, close the
    form and invalidate the hospital or pharmacy list query so the prompt updates.
  - **409:** an inline alert with a **Reload details** button. Nothing is
    overwritten silently.
  - **Any other failure:** an inline alert. The entries stay in the form.
- The panel stays behind its existing permission gates on both pages.

**Prompt** (new `BusinessProfilePrompt`, rendered on `/dashboard` next to
`StocktakeWorkShortcut`):

- **Who sees it:** for each hospital in the hospital list where `access_level` is
  `manager`, `business_profile_complete` is false and the holder has
  `workforce.hospital.manage`, it shows one `PanelLink` card. It does the same for
  each pharmacy in the pharmacy list where `business_profile_complete` is false
  and the holder has `pharmacy.access.manage`. Gating uses `Can` / `usePermissions`
  for convenience; the API enforces. Viewers who cannot edit never see it.
- **Release and tenant gates:** it renders nothing during a tenant transition,
  while lists are fetching or have failed, or when the destination page's
  capability is off. This matches the dashboard-shortcut rule in the feature-flag
  runbook.
- **Links** (superseded by [#1938](2026-12-01-org-details-and-security-tidy-design.md):
  the prompt now opens `/workforce/hospitals/<id>/details` and
  `/pharmacy/setup/<id>/details`, pages holding only those details, and
  `details=edit` is no longer read):
  - hospital: `/workforce?hospital=<id>&details=edit`. `/workforce` learns to take
    `hospital` as its initial choice when it is one of the viewer's choices, and
    otherwise falls back to its current default.
  - pharmacy: `/pharmacy/setup?pharmacy=<id>&details=edit`. The pharmacy workspace
    already reads `pharmacy` from the address.

  `details=edit` passes `defaultOpen` to the panel, which then opens and shows
  the form, because the profile is null.

- **When it stops:** when the profile is saved, because the list reports it
  complete. There is no dismiss control. D3 says the dashboard prompts "until
  complete", and the card is one quiet line that removes itself.
- It covers every editable hospital or pharmacy with no profile, legacy ones
  included (decision 6).

### 4. Two-step signup form

- **One form, two steps.** A single `useZodForm` instance holds both steps, with
  react-hook-form's default `shouldUnregister: false`. Leaving a step unmounts its
  inputs but keeps their values, so **Back** shows every entry again and nothing is
  lost on a step change.
- **Form schema:** `CustomerSignupInputContract.omit({ profile: true })`, extended
  with required-field messages for `name`, `owner.givenName` and
  `owner.familyName`, plus the existing owner email check. The form never sends
  `profile`.
- **Step 1** has Organisation name, Workspace type and State. State is a
  `FormSelectField` bound directly to `stateCode`, defaulting to `MH`. The
  copy-from-head-office hack is deleted. **Continue** runs
  `form.trigger(["name", "kind", "stateCode"])` and advances only when that is
  valid. Errors show inline and focus goes to the first invalid field.
- **Step 2** has Given name, Family name and Owner email. **Create workspace** runs
  `form.handleSubmit(create.mutate)` over the full schema, so a stale step-1 value
  still cannot submit. **Back** is a `type="button"` that returns to step 1 without
  validating.
- **Progress:** visible text "Step 1 of 2" / "Step 2 of 2" sits above the step
  heading. It is part of the heading's region, not a separate live region; the
  focus move announces it. There is no numbered list and no eyebrow.
- **Accessibility:** on every step change, focus moves to the step heading.
  The heading is an `h2` with `tabIndex={-1}`, reusing the existing
  `formHeading` focus and scroll effect, now keyed on the step.
- **Card:** per D1, the branding story panel shows on step 1 only. `page.tsx`
  keeps the metadata and the page `h1` with its existing intro line. The client
  form renders `TenantLoginCard` with `entry` set only for step 1 of a
  `not_started` receipt. Status screens (check email, provisioning, ready) keep
  `entry=false`.
- **Links:** "Sign in to an existing workspace" appears on step 1 only, so each
  task card has at most one secondary action (D1). On step 2 that action is Back.
- **Existing behaviour that stays:** "Start a fresh signup" after a failed create,
  and the release and availability gates.
- **In-flight and old signups:**
  - Receipts already submitted with a profile continue unchanged. onboarding-service
    replays its stored intake, and the initializers write the intake and the current profile from it.
  - Old tenants' profiles are backfilled at version 1. Profile-less legacy rows
    stay null and get the prompt.
  - A browser in the middle of the old form at deploy time holds its entries only
    in memory, as today. A reload shows the new form. Nothing is half-submitted,
    because the old form posts only on its final submit.
  - The v1 wire contract does not change for signup.

### 5. Head-office state is asked again (decided by the user 2026-11-30)

The panel asks for the head-office state, with any supported state allowed.
Helivanta does not store `Setup.StateCode` and does not tie the head office to
it. Reason: nothing in Helivanta uses the signup state, and storing it would add
a column and an initializer change for no consumer. The intake rule
(head office matches the signup state) still applies to profiles submitted at
signup, because onboarding-service enforces it there.

### 6. The prompt covers every editable resource without a profile (decided by the user 2026-11-30)

Every hospital or pharmacy the viewer can edit that has no profile gets the
prompt. That includes legacy profile-less tenants and hospitals added later
through `PUT /hospitals/:hospital`. One rule, "no current profile",
decides completeness, and no signup marker is needed on the list rows.

### 7. Copy (approved by the user 2026-11-30)

Unchanged copy is listed so that the whole screen can be reviewed. The user
approved every **new** and **changed** line below exactly as written on
2026-11-30. Any further change needs a new approval.

**Signup page (both steps)**

- Page heading (unchanged): "Bring your organisation into Helivanta."
- Intro (unchanged): "Start with your hospital or independent pharmacy. You can add your team after you sign in."

**Signup step 1**

- Progress (**new**): "Step 1 of 2"
- Step heading (**changed**, replaces "Create your workspace"): "Your organisation"
- Labels (unchanged): "Organisation name", "Workspace type" (options "Hospital", "Independent pharmacy"), "State" (options "Maharashtra", "Odisha")
- Error (**new**): "Enter your organisation's name."
- Primary button (**new**): "Continue"
- Link (unchanged, now step 1 only): "Sign in to an existing workspace"

**Signup step 2**

- Progress (**new**): "Step 2 of 2"
- Step heading (**new**): "You"
- Labels (unchanged): "Given name", "Family name", "Owner email"
- Errors (**new**): "Enter your given name.", "Enter your family name."
- Error (unchanged): "Enter a valid email address."
- Help (unchanged): "After email verification, you will own this workspace. Staff, professional credentials and operating permissions are set up separately."
- Secondary button (**new**): "Back"
- Primary button (unchanged): "Create workspace" / "Submitting…"
- Failure (unchanged): "We could not submit your workspace. Please try again." with "Start a fresh signup"

**Removed from signup:** "Owner login", "Organisation contact", "Organisation phone", "Include the country code, for example +91 followed by the phone number.", "Organisation email", every "Head office …" and "Main branch …" label, "Main branch uses the head office address", "Country: India". The ones still needed move to the panel below.

**Dashboard prompt**

- Region label (**new**): "Finish setting up"
- Card title (**new**): "Add organisation details for {name}"
- Card text (**new**): "Add a contact phone, organisation email and the head office and main branch addresses."
- Overflow line (**new**, approved by the user 2026-11-30 in the review fix pass): "More hospitals and pharmacies need organisation details."
- Overflow link (**new**, approved by the user 2026-11-30 in the review fix pass): "See all", to the list of what is left over (see section 2)

**Business profile panel**

- Heading, toggle, loading and load-failure copy (unchanged): "Organisation details", "View contact and addresses" / "Hide contact and addresses", "Loading organisation details…", "Could not load organisation details."
- Empty state (**changed**, replaces "Address and contact details were not captured at signup."): "Add your organisation's contact details and addresses."
- Edit button (**new**): "Edit details"
- Form labels (moved from signup, unchanged): "Organisation contact", "Organisation phone", "Include the country code, for example +91 followed by the phone number.", "Organisation email", "Head office address", "Head office address line 1", "Head office address line 2 (optional)", "Head office city", "Head office district", "Head office PIN code", "State", "Country: India", "Main branch", "Main branch name" (prefilled "Main branch"), "Main branch uses the head office address", "Main branch address", "Main branch address line 1", "Main branch address line 2 (optional)", "Main branch city", "Main branch district", "Main branch PIN code", "Main branch state"
- Field errors (**new**; these replace the contract's generic messages):
  - "Enter the phone number with its country code, for example +919876543210."
  - "Enter a valid email address."
  - "Enter address line 1."
  - "Enter the city."
  - "Enter the district."
  - "Enter a 6-digit PIN code."
  - "Enter the main branch name."
- Buttons (**new**): "Save details" / "Saving…", and "Cancel" (edit mode only)
- Success toast (**new**): "Organisation details saved."
- Conflict (**new**): "Someone else changed these details. Reload to see the latest version." with button "Reload details"
- Save failure (**new**): "We could not save the details. Try again."

### 8. Tests

Every new assertion is first run against code with the guarded behaviour removed,
to prove it can fail.

**Go (backend)**

- **Both PUT handlers:**
  - first save from null (version 0 → 1);
  - update at the current version;
  - stale `expectedVersion` returns 409 and the stored row is unchanged;
  - an unchanged submit returns 200 with no bump and no audit row;
  - replay at `expectedVersion + 1` with equal content returns 200;
  - an invalid profile returns 400, and so do unknown fields;
  - missing permission returns 403;
  - a non-manager in the same tenant, a cross-tenant request and a pharmacy row
    on the hospital route all return 404;
  - the expected-tenant mismatch;
  - the audit row has `business_profile_updated` and the exact `changed_fields`,
    and no profile value appears in the audit, log or outbox rows;
  - concurrent saves at the same version: exactly one is 200 and the other is 409.
    This needs real Postgres, not a mock.
- **Initializers:** without a profile they write no current profile. With a
  profile they write version 1. A replay of the original workspace command
  **after** a profile edit still succeeds (the regression this design exists to
  prevent). Removing the split between intake and the current profile must make this test fail.
- **Migrations:** the backfill sets version 1 only where intake exists. The trigger
  refuses an `onboarding_profile` update. The version trigger refuses a skipped
  or reused version, and the delete guard refuses a delete.
- **Reads:** the GET returns `business_profile` and `version`. The list rows report
  `business_profile_complete`.
- **Contract docs:** `go run ./cmd/contractdocs` and `-check`. The release generator
  check. The workforce-establishments and pharmacy generators with `--check`.
- **onboarding-service:** `BusinessProfileUpdate.Validate` table tests and the
  customercontract generator check.

**Vitest**

- **`signup-form.test.tsx` (rewritten):**
  - Continue is blocked by an empty name, the error is inline, and no request
    is made;
  - Back keeps every step-1 and step-2 entry;
  - focus lands on each step heading;
  - the progress text is right on each step;
  - the posted body has no `profile` and has `stateCode` from step 1;
  - the story panel shows on step 1 only;
  - no "A workspace of your own" eyebrow or numbered list renders;
  - the existing receipt, resend and availability tests keep passing.
- **`business-profile.test.tsx`:**
  - a null profile shows the form;
  - the PUT body carries `expectedVersion`, and the toast appears;
  - a 409 shows the conflict copy and a reload re-reads the profile;
  - edit is prefilled and Cancel discards the changes;
  - the same-address copy works;
  - inline validation messages appear.
- **`business-profile-prompt.test.tsx`:**
  - the card shows for an incomplete hospital the viewer manages, and is hidden
    without the permission, for a non-manager, when complete, on a list error,
    during a tenant transition and with the capability off;
  - the link targets are correct.
- **`dashboard/page.release.test.tsx`:** the acceptance baseline includes the
  prompt under its destination pages' flags.
- **`/workforce`:** the page honours a valid `hospital` parameter and ignores a
  foreign one.

**e2e**

- **`customer-signup.spec.ts`:** the two hospital and pharmacy submit tests walk
  both steps and assert that the posted body has no `profile`. The "reach signup"
  test asserts the step-1 heading and that no address field appears. Every
  existing receipt test stays green.
- **New `business-profile-completion.spec.ts`** (live stack, `login(page, specAdmin())`):
  - create a profile-less hospital via `PUT /hospitals/:id`;
  - the dashboard shows its prompt;
  - follow it, fill the form and save;
  - the toast appears, a reload of the panel shows the saved details, and the
    dashboard prompt is gone;
  - a pharmacist without the permission sees no prompt.
- `csp.spec.ts`, `navigation.spec.ts` and `smoke.spec.ts` stay green.

## What this slice does not cover

- Creating or renaming a pharmacy outlet, or renaming a hospital, from the
  profile. Outlets stay in Outlets setup and names stay in their own commands.
- History of earlier profile values beyond the audit's changed-field paths.
- Moving the profile schema out of onboarding-service's `customercontract`.
- Purging or redacting the signup-time profile from onboarding-service's
  retained intake.
- States other than Maharashtra and Odisha, or countries other than India.
- The umbrella's "5 screens, 1 email" journey count test.
- Mobile layout beyond no-regression.
- **Rollout.** See the Rollout section below.

## Rollout

Release checklist:

- [ ] Promote the API and the shell from the same revision, and record that revision
      in the release. The shell deployed before this change parses the profile view
      strictly, so it shows "Could not load organisation details." against the new
      API until it is replaced.
- [ ] From this change on, the shell parses read views tolerantly (unknown keys
      stripped), and a view without `version` reads as temporarily unavailable, so
      later additive changes do not need a lock-step promotion.
- [ ] An older API pod still inserting signup intake only gets its current profile
      from the insert triggers (version 1), so signups during the roll are not lost.
