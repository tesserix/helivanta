# Documentation centre delivery record

Issue: [#1931](https://github.com/tesserix/helivanta/issues/1931). See the [design](../specs/2026-11-30-documentation-centre-design.md).

## Implementation

- Canonical customer content: 23 articles and all 79 manual cases, with source/deployment/availability/acceptance distinctions.
- Protected server pages, per-page admission, protected search props and fixed-file download handler.
- Reader presentation in the existing persistent Shell; account/session/navigation lifecycle retained.
- Search, workflow/model/actor filters, detailed case pages, glossary, related guidance and heading links.
- Versioned printable customer PDF and blank CSV, generated from the same corpus with hashes and validation.
- Canonical baseline route classifications; no business capability activation or new backend API.
- Focused identity, protection, content, component, middleware and shell tests.
- Hosted production build and standalone browser acceptance workflow.

## Evidence to retain in the pull request

Record commands actually executed, focused failures and fixes, exact hosted CI revision, production build outcome and browser screenshots. Do not equate the 79 documented manual procedures with executed pharmacy acceptance. A real-provider sign-in, clinical/pharmacy/finance content review, and production rollout remain separate evidence.

Follow the repository's hosted build gate and required checks before merging. Use the normal GitOps/release process only with applicable production rollout approval. Report exact merged/deployed revisions and any remaining acceptance limits.
