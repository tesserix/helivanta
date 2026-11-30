# Plan: two-step signup, organisation details after sign-in

**Issue:** [#1767](https://github.com/tesserix/helivanta/issues/1767), decision D3.
**Spec:** [2026-11-30-two-step-signup-design.md](../specs/2026-11-30-two-step-signup-design.md).
The user approved the spec's decisions 5 and 6 and all of its copy on 2026-11-30.
**Depends on:** onboarding-service PR #64 (`4e623d67`, branch
`feat/helivanta-1767-profile-update`), pinned in `backend/go.mod` as
`v0.0.0-20261130002759-4e623d67da2e` and in `packages/api/package.json` by tarball sha.

## Global Constraints

- **Test first.** Every task writes its test, watches it fail (RED), then implements
  it (GREEN).
- **Mutation checks.** Before commit, remove each of these guards, confirm the
  named test fails, then restore it:
  - the version guard;
  - the write-once trigger on `onboarding_profile`;
  - the prompt's permission gate;
  - the prompt's manager gate.
- **One owner.** Workforce owns the hospital profile and PharmaConnect owns the
  pharmacy profile. Modules never import each other. Every write runs under
  `WithTenant` or `WithTenantCommand`.
- **New tables:** forced RLS and the `tenant_isolation` policy. Migration IDs are
  append-only. Re-check both IDs against `origin/main` right before writing them.
- **Errors:**
  - cross-tenant, out-of-scope or wrong-kind: 404;
  - missing permission: 403;
  - stale version: 409;
  - invalid body or unknown fields: 400.

  `respond.*` writes every response.

- **Data in audit and logs.** Audit rows carry action and changed-field names
  only. No profile value enters an audit row, a log or an event.
- **Frontend:**
  - data through `useApiQuery`/`useApiMutation` (or the package's query
    hooks);
  - forms with `useZodForm` + `Field` + `noValidate`;
  - sonner toasts;
  - `Can`/`usePermissions` for gating;
  - design tokens only, no native `<select>`;
  - copy exactly as approved in spec section 7.
- **Commits:**
  - conventional messages ending `(#1767)`, with no AI attribution;
  - stage by explicit path, and never stage `.idea/`, `.serena/`,
    `apps/shell/AGENTS.md` or the 2026-11-16 employer-access drafts;
  - do not push.
- **No local apps or Docker started by hand.** testcontainers through the Go
  harness is fine.

## Tasks

### T1. Pin the new onboarding contract

- **Files:** `backend/go.mod`, `backend/go.sum`, `packages/api/package.json`,
  `pnpm-lock.yaml`. In the lockfile, substitute the sha only; no re-resolve
  drift.
- **Check:** `go build ./...`, then `pnpm install --frozen-lockfile`.
- **Exports:** `packages/api/src/customer-signup.ts` re-exports
  `CustomerBusinessProfileUpdateContract` and `CustomerBusinessProfileViewContract`
  from `@tesserix/onboarding-contracts/customer-signup`.

### T2. Workforce storage (`0124_workforce_business_profiles`)

> Revised during implementation: the current profile is stored as columns on
> `workforce_hospitals`, not in a new table (spec section 2 ruling). A new
> `workforce_` table broke `workforce_assignment_selection_integrity()`, which
> `business_profile_seal_test.go` now pins.

- **Files:** new `backend/internal/modules/workforce/business_profiles.sql`;
  `module.go` (embed it and append the migration).
- **Schema:** `workforce_business_profiles`:
  - columns: `tenant_id`, `hospital_id`, `profile jsonb NOT NULL` (object,
    at most 8192 octets), `version bigint NOT NULL >= 1`, `updated_at`;
  - primary key `(tenant_id, hospital_id)`, with a foreign key to
    `workforce_hospitals`.
- **Triggers:**
  - `workforce_business_profile_version`: forces 1 on insert, and on update
    forces `OLD+1` and the same keys;
  - a delete/truncate refusal;
  - `workforce_require_hospital_establishment` on insert and key change;
  - `workforce_hospital_onboarding_profile_write_once`, which raises `23514`
    when `onboarding_profile` changes.
- **RLS and grants:** ENABLE and FORCE RLS, with the `tenant_isolation` policy.
- **Backfill:** `NO FORCE` RLS on `workforce_hospitals`, then
  `INSERT … SELECT … WHERE onboarding_profile IS NOT NULL AND establishment_kind='hospital'`,
  then `FORCE` again.
- **Test** (`business_profile_store_test.go`): a harness on migrations
  `[:upTo0123]` seeds an intake row, then migrates the rest. Assert:
  - the backfill creates version 1;
  - `UPDATE onboarding_profile` fails;
  - `version = version + 2` fails;
  - `DELETE` fails;
  - a pharmacy-kind row cannot get a profile.

### T3. Pharmacy storage (`0078_pharmacy_business_profiles`)

> Revised during implementation: the migration also extends the operating-choice
> and hospital-stocktake seals as 0077 does. Without that, five existing pharmacy
> seal tests failed.

- **Files:** new `backend/internal/modules/pharmacy/business_profiles.sql`;
  `module.go`.
- **Schema:** the same shape on `pharmacy_business_profiles`
  `(tenant_id, pharmacy_id)`, with a foreign key to `pharmacy_organizations`.
- **Write-once:** intake is already write-once through
  `pharmacy_organization_immutable`. A test asserts that.
- **Test:** the same set as T2, without the kind assertion.

### T4. Initializers write the current row

- **Files:** `workforce/customer_workspace.go`, `pharmacy/customer_workspace.go`.
- **Change:** when `in.Profile != nil`, insert `(tenant, resource, profile, 1)` in
  the same transaction. Replay keeps comparing `onboarding_profile` only.
- **Test:** extend `internal/customeronboarding/workspaces_test.go`:
  - a profile signup creates current version 1;
  - a profile-less signup creates no row;
  - after a PUT edit, replaying the original command returns 200 and does not
    change the current row.

### T5. Hospital GET/PUT and list flag

- **File:** `workforce/business_profile.go`.
- **GET** keeps its scope and audit and reads the current row. It returns
  `BusinessProfileView{Profile, Version}`, or `{nil, 0}` when there is no row.
- **PUT** `func (h *handlers) putBusinessProfile(c *gin.Context)`:
  1. `profileScope`, `decode` into `customercontract.BusinessProfileUpdate`, then
     `Validate` (400 on failure).
  2. In `h.transaction`: `requireStaffAccess(writing=true)`, then the hospital-kind
     row (404 when missing).
  3. Take the advisory lock `workforce-business-profile:<tenant>:<id>`, then read
     the current row.
  4. Decide with the shared helper `businessProfileDecision(current *row, in) (write, replay bool, err)`:
     - same content at `expected` or `expected+1`: replay, no write and no
       audit;
     - version differs: `errBusinessProfileVersion`, which maps to 409;
     - `expected` 0: insert;
     - otherwise: guarded update with `RowsAffected` 1.
  5. Audit `business_profile_updated`, resource type `workforce_hospital`, with
     `changed_fields` from `businessProfileChanges(old, new) []string`.
- **Route:** `module.go` adds
  `g.PUT("/:hospital/business-profile", PermHospitalManage, h.putBusinessProfile)`.
- **List:** `hospital` gains
  `BusinessProfileComplete bool json:"business_profile_complete"`, and
  `listHospitals` selects it with `EXISTS`.
- **Test** (`business_profile_test.go`): the spec's PUT matrix (first save, update,
  stale 409 with the row unchanged, unchanged submit with no audit, replay, 400s,
  403, the 404 set, expected-tenant 409 `session_changed`, exact
  `changed_fields`, no values in audit) and concurrent saves (one 200, one 409).
  Also the list flag before and after a save.

### T6. Pharmacy GET/PUT and list flag

- **File:** `pharmacy/business_profile.go`. Same semantics as T5, with scope from
  `pharmacyPrincipal`, `registryID` and `pharmacyVisible(…, registryManager(c))`.
- **Resource type** `pharmacy_organization`; advisory lock through `stockLock`.
- **Route** in `registry.go`:
  `g.PUT("/pharmacies/:pharmacy/business-profile", PermAccessManage, h.putBusinessProfile)`.
- **Errors:** `catalogueError` gains the `errBusinessProfileVersion` case (409).
- **List:** `pharmacyOrganization` gains
  `BusinessProfileComplete *bool json:"business_profile_complete,omitempty" gorm:"->"`.
  `listOrganizations` selects it; nothing else sets it, so other responses omit
  the field.
- **Shared code:** the helpers are duplicated. Modules cannot share code without
  a `pkg/`, and the logic is about 30 lines. A Ruling records this.
- **Test:** the matrix from T5.

### T7. Release, contract docs, access ledger, domain docs

- **Release:** `contracts/release-capabilities.json` adds both PUTs, with
  `staff_core` and `pharmacy_setup`. Regenerate with
  `node scripts/generate-release-capabilities.mjs`, then `--check`.
- **Contract docs:** `cd backend && go run ./cmd/contractdocs && go run ./cmd/contractdocs -check`.
  This runs before the inventory.
- **Access ledger:** run `node scripts/staff-operational-access-inventory.mjs --check`.
  For each named pinned file, review the change and re-pin its sha256. Classify the
  two PUTs like the GETs (`governance_recovery`), then regenerate.
- **Docs:** update
  - `docs/api/domains/workforce.md` and `docs/api/domains/pharmacy.md` (PUT,
    version, list flag, tables);
  - `docs/design/automated-customer-onboarding.md` (signup no longer collects the
    profile, intake versus current, the new routes).

### T8. Two-step signup form

- **Files:** `apps/shell/app/signup/signup-form.tsx`, `signup-form.test.tsx`,
  `page.tsx`.
- **Shape:**
  - `const [step, setStep] = useState<1 | 2>(1)` with one `useZodForm` over
    `signupFormSchema = CustomerSignupInputContract.omit({ profile: true }).extend(…)`;
  - `next()` triggers `["name","kind","stateCode"]`;
  - `back()`;
  - the heading ref is focused on every step change;
  - progress text `Step {n} of 2`.
- **Card:** the form owns `TenantLoginCard`. `entry` is true only for step 1 of a
  `not_started` receipt. `page.tsx` passes its heading and intro as children.
- **Removed:** the profile fields, `AddressFields`, the same-address state and
  the state copy hack.
- **Tests:**
  - the step-1 errors, with no request;
  - Back keeps entries;
  - focus on each step heading;
  - the posted body has no `profile` and its `stateCode` is from step 1;
  - the story panel appears on step 1 only;
  - the no-eyebrow and no-numbered-list guard;
  - all existing receipt tests still pass.

### T9. Editable business profile panel

- **Files:** `apps/shell/components/organization/business-profile.tsx` and its test.
- **API:** new `packages/api` function
  `putCustomerBusinessProfile(tenantId, kind, resourceId, body)`, parsed by
  `CustomerBusinessProfileUpdateContract` and returning the view contract. New
  hook `useSaveCustomerBusinessProfile`, using `useApiMutation` with the
  `suppressErrorToast` pattern.
- **Component:**
  - props gain `defaultOpen?: boolean`;
  - a null profile opens the form; a saved profile shows details and Edit
    details;
  - Cancel discards changes;
  - Save sends `{profile, expectedVersion}`, shows the toast, sets the query data
    and invalidates the hospital and pharmacy list keys;
  - a 409 shows the conflict alert and Reload details;
  - any other error shows the save-failure alert.
- **Form:** `AddressFields` and the same-address checkbox move here, with
  `business-profile-` ids. The field error messages are the approved copy.
- **Test:** the cases in spec section 8.

### T10. Dashboard prompt and `/workforce?hospital=` deep link

- **Files:**
  - new `apps/shell/components/organization/business-profile-prompt.tsx` and its
    test;
  - `apps/shell/app/(workspace)/dashboard/page.tsx`;
  - `apps/shell/app/(workspace)/workforce/page.tsx`, so that
    `useSearchParams().get("hospital")` picks the initial choice when it is one of
    the viewer's choices, and `details=edit` passes `defaultOpen`;
  - `apps/shell/components/pharmacy/pharmacy-workspace.tsx` (`details=edit` passes
    `defaultOpen`);
  - `packages/api/src/workspace.ts`, where `Hospital` gains an optional
    `business_profile_complete`;
  - `packages/api/src/pharmacy.ts`, where `PharmacyOrganization` gains the
    optional field.
- **Prompt behaviour:**
  - it renders nothing during a tenant transition, while the identity is
    missing, while a list is fetching or has failed, or when the destination
    page's capability is off;
  - hospital cards: `can("workforce.hospital.manage")`, the hospital's
    `access_level === "manager"` and `business_profile_complete === false`;
  - pharmacy cards: `can("pharmacy.access.manage")` and
    `business_profile_complete === false`;
  - the cards sit in a `nav` named "Finish setting up".
- **Tests:**
  - shown and hidden cases, and each gate's mutation;
  - the link targets;
  - the workforce deep link;
  - `page.release.test.tsx` still green.

### T11. e2e

- **`e2e/tests/customer-signup.spec.ts`:** walk both steps, and check that the
  posted body has no `profile`. The "reach signup" test asserts the step-1
  heading and no address fields.
- **New `e2e/tests/business-profile-completion.spec.ts`:**
  1. `login(page, specAdmin())`;
  2. create a profile-less hospital and manager access through the API with the
     page's session;
  3. check that the dashboard prompt appears;
  4. follow it, fill the form and save;
  5. check the toast, then reload and check the saved details;
  6. check that the prompt is gone.

  A second test logs in as a pharmacist without the permission and checks that
  no prompt appears.

- **Check:** `pnpm --filter e2e lint type-check format:check`.

## Gates before handing back

- **Backend** (from `backend/`, with `GOTOOLCHAIN=go1.27.4`):
  - `gofmt -l`, `go vet ./...`;
  - `go test -race -timeout=20m ./internal/modules/workforce/... ./internal/modules/pharmacy/... ./internal/customeronboarding/... ./internal/release/...`;
  - `go run ./cmd/contractdocs -check`;
  - `make lint-go` if it is available offline.
- **Frontend:** `pnpm turbo lint type-check test format:check --filter=@helivanta/shell --filter=@helivanta/api --filter=e2e`,
  with `PATH` set to Node v24.21.0 and the two `NEXT_PUBLIC_` variables.
- **Generators:** `node scripts/generate-release-capabilities.mjs --check`,
  `node scripts/staff-operational-access-inventory.mjs --check`.

## Review Focus

1. **The version guard and replay rules.**
   - Same content at `expected` or `expected+1` is a 200 with no write. A
     different version is a 409.
   - Concurrent first saves are serialised by the advisory lock, and the DB
     version trigger is the backstop.
2. **Write-once intake.**
   - The workforce trigger refuses an `onboarding_profile` change. The pharmacy
     statement trigger is unchanged.
   - Initializer replay after an edit still succeeds.
3. **Data in audit.** `changed_fields` names only; no values in audit, logs or
   events.
4. **The prompt's gates.** Permission, manager access, completeness, release
   capability and tenant transition. A viewer who cannot edit never sees the
   prompt.
5. **Rollout.** The strict view Zod gains `version`, so the API and shell must be
   promoted from the same revision (spec limitation).
