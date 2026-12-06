# Bounded published catalogue source

Epic #1990 and stories #619/#988 remain open. PR #2080 in native stack #2081
adds an internal owner source port; it does not deliver the template or bulk
import workflows, register an HTTP route or establish clinical authority.

## Contract and implementation

`stockproduct.CatalogueBatchSource` accepts 1–100 distinct UUIDv7 pack-version
IDs and returns all current active published projections in input order to one
callback. It fails closed on incomplete/stale/staged/inactive selections or
source failure. It retains one source system frame and publication hold through
the callback. Callers must use the supplied context for nested reference checks
and complete their own authorized commit before returning.

The batch query first narrows product owners by the pinned version IDs, then
checks each owner's current version and active status. The shared projection
hydrator retains the literal 21-row limit for existing search/single-pack calls;
only the bounded new port uses 100. No search truncation or legacy predicate is
relaxed. Existing command-level reference guards remain suitable for already-
adopted items; full projections support bounded new-pack acquisition. Generic
templates must not require adoption of an arbitrary brand to establish identity.

## Hosted evidence and pending gates

At `9b77b87a`, job `145886601970` in run `47587701647` failed all seven focused
cases because the existing runtime guard did not implement the new capability.
The log was inspected before implementation. Acceptance now includes an eighth
case that composes the existing reference guard using the retained context and
one source connection. Current-head green evidence is tracked on PR #2080.

On `519d1923`, focused job `145895940118` passed seven of eight cases, including
100 anchors, actual reader role, one connection/set query/hold, retained reference
composition, publisher exclusion/release and staged/recall denial. The remaining
stale-anchor case used a date-only source change that the owner correctly
deduplicated as identical facts. Its fixture now changes the brand fact as well,
creating a real superseding version; the stale-reference refusal remains intact.
This is test-fixture correction, not relaxed source eligibility.

Required source cases include 100 ordered anchors and exact ingredients/units,
one non-bypass `hms_app` connection/set query/hold, source-bound validation,
staged-active → published → recalled eligibility, missing/stale anchors,
consumer failure/cancellation, publication waiting on and then leaving the real
source boundary, and source-read failure rather than empty success.

The existing 100,000-pack runtime-reader fixture gains a fifth case for 100
distributed exact anchors. It inspects the actual owner SQL plan under
`hms_app`, with the unchanged 1,000 large-node visit ceiling. The four established
prefix/similar search gates remain unchanged. Synthetic execution times are not
production latency or p95 evidence.

## Source review scope

The two existing catalogue search/adoption source records were re-reviewed for
the shared reader helper. Only their Drugmaster reader digest and rationale were
changed; mixed authority classifications, resource scopes, registration pins and
all remaining clinical/Staff/operating-authority obligations are preserved.
The generator still reports 1,382 surfaces and 1,218 unclassified; it asserts no
runtime acceptance. No new source port is treated as a grant to a template user.

Source rights, qualified review, actual owner transactions/recovery, UI/consumer
acceptance, supported operating models and real customer metrics remain required.
No local tests/builds/apps/containers, live source publication, migration or
production rollout were performed.
