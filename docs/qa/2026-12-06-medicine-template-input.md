# Outlet template intent: request-boundary evidence

Epic #1990, story #988 and closure #2012 remain open. This slice implements the
canonical request boundary, not the template workflow or a released endpoint.

## Owner and contracts

PharmaConnect owns exact tenant/pharmacy/outlet template revisions. The proposed
journey and API/data contract are in
[the medicine specification](../superpowers/specs/2026-12-05-medicine-identity-formulary.md#proposed-outlet-templates-988).
`contracts/pharmacy.json` owns both Go request types and Zod schemas. The new
models are additive and have no registered consumer route. No role assignment,
clinical approval or release availability changes in this slice.

Product lines pin an outlet item/version; generic lines pin the canonical
formulation/version without requiring a branded local SKU. Both declare explicit
issue quantities/units. These are separate strict identity variants, generated
from canonical variant rules into Zod and Go presence validation. Resolving their
references, preserving exact source versions and requiring deliberate
pack selection for a generic intent remain owner/consumer transaction gates;
parsing this body does not satisfy them. All test data is synthetic.

## Observed hosted red

- Commit `ed94b477`: focused job `145868721308` failed all 12 new Zod cases
  because the canonical schema did not exist.
- Commit `2ca4ae544a2305932a2695525207b32bae4aa0fa`: focused contract job
  `145871278727` passed 13 Zod cases, including Unicode scalar-length parity.
  The installed Zod 4.6.x implementation counts string code points; no shared
  generator change or new length-policy flag is necessary.
- On that same commit, Go job `145871278940` ran the isolated HTTP input boundary
  with the generated owner type. Thirteen cases passed, while five returned
  200 instead of 400: impossible calendar date, UUIDv4 anchor, control character
  in name, control character in reason and whitespace-only name. Missing/null
  fields, quantities, unknown authority/pack fields and Unicode bounds already
  behaved as asserted.

The targeted implementation adds the owner's strict JSON/date/UUID/text checks;
it leaves generated numeric/enum/required/array validation in place. Explicit
Zod control-character cases supplement the original boundary tests. Current-head
green evidence is tracked on PR #2078; earlier results are not final acceptance.

On `11c8520e`, hosted jobs `145874781536` and `145874781614` passed all 16
Zod cases and all 18 Go input cases. The broader web job then rejected the
generated negative control-character regex under `no-control-regex`. Its
equivalent positive allowed-character range now lives in the canonical input;
control rejection and Unicode tests are retained, and focused API lint is added.
No linter rule is suppressed. Fresh-head checks remain required.

On `f2872825`, hosted Go job `145892772557` observed five further failures:
the generic local-item shortcut was accepted, a standalone canonical formulation
was rejected, a BOM-only label was accepted, and BOM/NEL output normalization
differed from the browser. Those failures drive the identity-variant and trim
corrections; they do not establish runtime template persistence or authority.
Additional HTTP cases retain rejection of mixed identities and missing generic
version references. Current-head evidence remains on the PR.

## Unexecuted delivery gates

Template routes, current Staff/access source review, exact outlet/source locks,
immutable audited revisions and recovery lookups, concurrency/effective history,
UI, permitted live-stock visibility, generic expansion and actual Global API to
owner/consumer acceptance remain unimplemented by this slice. Catalogue-write
permission is not professional authority or configuration publication approval.
No real customer, licensed dataset, 30-day metric, migration or production rollout
is claimed. The full 22-case/operating-model acceptance remains open.
