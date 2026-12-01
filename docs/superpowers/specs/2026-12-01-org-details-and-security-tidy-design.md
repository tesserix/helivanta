# Organisation details open on their own; Workforce and workspace security tidy

**Issue:** [#1938](https://github.com/tesserix/helivanta/issues/1938) (follow-up to
[#1767](https://github.com/tesserix/helivanta/issues/1767)). The owner approved the
direction and the copy "Add details" and "Add hospital" on 2026-12-01.
**Changes:** [two-step signup spec](2026-11-30-two-step-signup-design.md) section 3
(panel and dashboard prompt), which this spec supersedes for the prompt's links.
**Source reviewed:** helivanta `edbb1846`.

## Problem

The dashboard prompt "Add organisation details for {name}" links to
`/workforce?hospital=<id>&details=edit`. That page leads with the expanded
"Add a hospital" form, and the details form opens further down, so the first
form the owner saw was the wrong one and they created a second hospital by
mistake. The pharmacy prompt has the same shape on `/pharmacy/setup`.

Workspace security shows "Reapply required MFA" and "Refresh security" even
while required MFA is active, the two buttons touch, and a failed reapply tells
the owner to use "Refresh security".

## Decisions

### D1. One page per resource kind, holding only its organisation details

- Hospitals: `/workforce/hospitals/[hospital]/details`.
- Pharmacies: `/pharmacy/setup/[pharmacy]/details`.

Each page renders only `BusinessProfilePanel` for the addressed resource,
opened, so the audited read runs at once. With no profile the form shows and
its first field, "Organisation phone", takes focus, which scrolls it into view.
With a profile the saved details show with "Edit details"; choosing it opens
the form with the same first-field focus.

The routes sit under the page the details lived on before, so the shell's
header and page panel keep naming "Staff directory" and "Outlets & access".
Both are classified in `contracts/release-capabilities.json` (`staff_core`
and `pharmacy_setup`, the capabilities of the parent pages and of the
business-profile routes), so the shell's release gate covers them. Nested
dynamic pages do not get `zones.ts` entries (they are not navigation
destinations), as with the existing receiving and emergency case pages.

The page heading is the panel's existing "Organisation details". No hospital or
pharmacy name is shown: the API has no single-resource read for either, and
paging the whole list to find one name would be an unbounded read. The prompt
that leads here already names the resource.

### D2. Gating matches today's

- Hospital page: `workforce.hospital.manage`. Pharmacy page:
  `pharmacy.access.manage`. These are the permissions the prompt and the old
  in-page panels checked. A viewer without it sees no panel and no read is made.
- The hospital manager check (`access_level === "manager"`) came from the list
  row, which this page does not have. The owner API already enforces it:
  `GET …/business-profile` runs `requireStaffAccess(…, writing=true)` and
  answers 404 for anyone but a manager, which the panel shows as its existing
  "Could not load organisation details." Fail closed: no details are shown
  until the owner says this viewer may read them.
- The resource id in the address is not authority; the API decides.

### D3. API contract unchanged

`GET/PUT …/business-profile` with `expectedVersion` are used exactly as before
through `useCustomerBusinessProfile` / `useSaveCustomerBusinessProfile`.

### D4. Dashboard prompt

- Links go to the D1 routes.
- Each card shows a visible "Add details" action, styled as a button. The
  whole card stays one link (a button inside a link is invalid HTML), so the
  link's name still starts with "Add organisation details for {name}".
- "See all" is unchanged: `/workforce?business_profile=missing` or
  `/pharmacy/setup?business_profile=missing`. Those lists still open the
  selected resource's details panel, and with D5 the details panel is now the
  first form on the Staff page.

### D5. Workforce: "Add hospital" on request

"Add a hospital" is no longer a leading panel. A secondary (outline)
"Add hospital" button sits next to the hospital picker, or alone in that row
when there is no hospital yet, and opens the same form (name, grant checkbox,
"Create hospital") below the row, focused on "Hospital name". It closes after a
hospital is created. Gated as before on `workforce.hospital.manage`.

The Staff page's collapsed details panel stays for managers; it no longer
reads `details=edit`, which nothing links to any more. `hospital=<id>` still
chooses the initial hospital. The pharmacy setup page drops `details=edit` too.

### D6. Workspace security

- "Required MFA is active" (`applied`): status only, no buttons, no other line.
- "Reapply required MFA" shows only when the state needs attention (neither
  `applied` nor `pending`) and the owner can reconcile; it stays disabled while
  its own request is in flight. While `pending` the page polls (existing) and
  shows the pending line without a button.
- "Refresh security" is removed: the page reads status on load and polls while
  pending. The reapply failure text drops its "Refresh security" clause and
  becomes "Could not request the change. Sign out and sign in again if your
  authentication is older than five minutes." (existing words, one clause
  removed; listed for the owner's confirmation).
- The managed-policy line still shows when the state needs attention and the
  owner cannot reconcile.

## What this does not cover

- Showing the hospital or pharmacy name on the details page (needs a
  single-resource read in the owner APIs; a separate contract change).
- A list page for "See all"; it keeps today's filtered pickers.
- Any change to the business-profile API, its audit, or the panel's copy.

## Tests

- `business-profile-prompt.test.tsx`: new hrefs; "Add details" visible on each
  card; existing gating and "See all" cases unchanged.
- New `organisation-details-page.test.tsx` (`renderWithProviders`): hospital and
  pharmacy pages read only the addressed resource's profile, show the form with
  "Organisation phone" focused; no permission → no read; a 404 shows the
  existing load failure.
- `business-profile.test.tsx`: "Edit details" focuses the first field.
- `workforce/page.test.tsx`: "Add hospital" button opens the form; no form
  before it is chosen; no button without the permission; creation still works.
- `hospital-deep-link.test.tsx`: `details=edit` no longer opens details;
  `business_profile=missing` still does.
- `pharmacy-workspace.test.tsx`: `business_profile=missing` still opens details.
- `security-panel.test.tsx`: applied shows no buttons; drifted shows one
  reapply button and no "Refresh security"; pending shows no button; failure
  text.
- `dashboard/page.release.test.tsx`, `packages/api` release-capability test:
  new routes classified.
- e2e `business-profile-completion.spec.ts`: follows the prompt to the new
  route and saves there.
