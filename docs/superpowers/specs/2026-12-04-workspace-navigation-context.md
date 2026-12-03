# Workspace navigation follows onboarding type (#1967)

The owner reproduced hospital shortcuts after signing up an independent pharmacy.
Onboarding type selects the workspace product context; current release capabilities
and permissions then select the enabled destinations within that context.

Workforce already retains the initial establishment's `establishment_kind` and
the `workforce_workspace_onboarding / workspace_initialized` audit. Read that
owner-held registration, bound to the verified tenant, through a minimal
`GET /v1/workforce/workspace-context` projection. Return only tenant, subject and
kind. No names, Staff, hospital or pharmacy identifiers are disclosed. Missing,
ambiguous or unavailable registration fails closed with 503. Never infer the
kind from role names, display names, grants, local storage or later-added outlets.

The API package validates the account-bound response. Dashboard and navigation
intersect canonical zone/page workspace-kind declarations with the existing
release classifications and permissions. Hospital contexts retain their released
hospital modules, including pharmacy. Pharmacy contexts retain pharmacy and
shared account, branding, security and documentation destinations. Hospital Staff
workspaces are distinct from the independent Pharmacy Staff alias. Unknown kind
shows shared destinations and a recoverable unavailable state, without guessing.

This changes navigation, not API authorization, module entitlements, clinical
authority or release flags. Module availability continues to use the existing
effective account capability snapshot; no subscription-management workflow is
introduced. Existing independent employer/Staff actions retain their current
source checks. The registration is immutable and this slice adds no migration.

Verify hospital/pharmacy kinds, unchanged kind after later registrations, ordinary
members, tenant/subject drift, unknown/ambiguous source, dependency failures,
release-off behavior and account switching. Observe the rendered regression fail
before implementation. Run allowed focused checks and hosted protected checks;
release through production approval/Kargo and repeat the real Test Pharmacy
dashboard and onboarding journey. Keep passwords, mailbox addresses and MFA
material out of committed evidence.
