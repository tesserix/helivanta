# Workspace UI and branding

The shell remains Next.js 16 / React 19 with Tailwind CSS 4. `/workforce` reads and writes the workforce API; `/settings/branding` edits the signed-in tenant's published branding. No sample records are bundled into either screen.

## Onboarding context and navigation (#1967)

`GET /api/v1/workforce/workspace-context` is a Workforce-owned, authenticated
Global API projection of the initial onboarding registration. It returns
`{tenant_id, subject, kind}`, with the canonical onboarding kind `hospital` or
`pharmacy`. Any current tenant member may read this minimal metadata; it discloses
no employer identifiers, Staff details or professional authority. Supplied query
parameters are rejected (400). Expected-tenant/account drift is 409. Missing,
ambiguous or unavailable initial registration is
`503 workspace_context_unavailable`; all responses are `Cache-Control: no-store`.

The owner reads only its tenant's initial establishment anchored by the retained
`workforce_workspace_onboarding / workspace_initialized` audit. Later hospitals,
pharmacies, permissions and access grants do not redefine the onboarding kind.
Dashboard and rail use the same zone/page kind declarations, intersected with
current effective release capabilities and permissions. Hospital workspaces can
show enabled hospital and pharmacy modules. Independent pharmacy workspaces show
pharmacy modules, Pharmacy Staff and shared account/security/documentation tools.
Unknown or switched context withholds product-specific shortcuts. The dashboard
shows a checking state until the current account-bound kind is verified, then
exposes its workspace overview and business-profile controls. Shared account,
security and documentation tools keep the same canonical zone/page, permission
and effective-release filtering as the rail. Baseline security remains reachable.
This is navigation
context, not a new authorization or tenant-module subscription system.

Ordinary sign-in can finish password/MFA admission before the onboarding owner
has initialized its audited establishment. The client may retry only the
`503 workspace_context_unavailable` read, at most six times after the initial
attempt. Each attempt is bounded to five seconds; retry delays start at one
second, double and cap at eight seconds. No provisioning command is issued by
the read. Refused authentication/scope, unrelated authorization failures and
malformed or mismatched bodies are not retried. Account changes cancel the old
request/retry and require the new account's verified response. During an actual
background read failure, the previous kind is withheld. A healthy same-account
refresh retains the verified kind and mounted drafts. Exhaustion shows an
actionable read failure with explicit retry; it never infers a kind from roles,
permissions or signup hints.

Staff access and reviewer appointments also use this verified context. Independent
pharmacies see pharmacy reviewer scopes and named pharmacy employers, without a
hospital selector or hospital assignment panels. Unverified context withholds the
form; background refresh does not discard a verified same-account draft. Existing
IAM/Workforce source validation remains authoritative for every command.

The new read and navigation behavior require coordinated API/Shell release;
candidate tests and source registration alone are not deployed acceptance.

| Route                               | Authorization and behavior                                                             |
| ----------------------------------- | -------------------------------------------------------------------------------------- |
| `GET /api/v1/workforce/hospitals`   | Signed session, current tenant membership, explicit hospital grants; cursor pagination |
| `GET /api/v1/workspace/branding`    | Signed session and current tenant membership; tenant comes from the session            |
| `PUT /api/v1/workspace/branding`    | Same plus `workspace.branding.manage` (tenant administrator); idempotent replacement   |
| `GET /api/v1/auth/branding/:tenant` | Anonymous, rate limited; deliberately public display fields only                       |

Branding fields are `display_name` (1–100 characters), `welcome_text` (up to 240), `logo_url` (optional public HTTPS image URL, no credentials, query or fragment), `theme` (`teal`, `blue`, `indigo`), and `login_layout` (`centered`, `split`). Invalid fields, unknown properties, multiple JSON objects and oversized bodies are rejected. Logo images load in the browser with no referrer; the API does not fetch URLs. This release accepts an existing image URL, not uploads. The separate GCS/ClamAV upload pipeline remains required before file upload support.

A branded link is `/login?tenant=<tenant UUID>`. Its hint only selects public appearance through the OIDC redirect; authenticated data and branding always use the verified session. Branding editors cannot insert HTML, scripts, custom CSS, credential forms or redirects. Every layout and authenticated workspace retains the Tesserix attribution/copyright footer.

Hospital administrators explicitly confirm their own manager grant when creating a hospital. Hospital creation and the access grant are two idempotent API calls; a partial failure leaves the same form/id available for retry. Staff add/edit requires a hospital manager; a reader sees the directory without mutation controls. Hospital switching resets staff drafts. The filter is explicitly limited to the current page; it does not pretend to search the entire hospital directory.

```mermaid
flowchart LR
 Owner[Authenticated tenant owner] -->|Permission + session tenant| Editor[Branding editor]
 Editor -->|Strict PUT| API[Workspace API]
 API -->|One transaction| DB[(PostgreSQL + forced RLS)]
 DB --> Audit[Append-only branding audit]
 Visitor[Login visitor] -->|Cosmetic tenant hint| Public[Rate-limited public branding]
 Public --> DB
 Visitor --> OIDC[Existing Zitadel password + MFA]
 OIDC --> Session[Verified HMS session]
 Session --> Hospital[Explicit hospital grant]
 Hospital --> Staff[Hospital-local staff API]
```

Migration `0001_workspace` adds only `workspace_branding`, `workspace_branding_audit`, their RLS policies and audit triggers. It does not alter staff/clinical tables. Apply before deploying the new API. Rollback retains these tables and their history; do not drop them. A new production migration requires the specific release approval defined in the working agreements.
