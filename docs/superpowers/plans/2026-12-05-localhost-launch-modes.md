# Localhost launch modes implementation

Issue [#1980](https://github.com/tesserix/helivanta/issues/1980),
[scope](../specs/2026-12-05-localhost-launch-modes.md).

1. Reproduce HTML-success/CSS-failure on the existing 4399 standalone server.
2. Reuse existing local and remote runners through explicit package commands.
3. Test CLI fail-closed defaults and invalid flags before implementation.
4. Test missing assets before implementation; gate remote startup, local
   verification and hosted compiled-UI acceptance on real asset responses.
5. Document data ownership, URLs, local persistence, write selection and teardown.
6. Verify real production-backed localhost sign-in and read-only behavior;
   verify full local stack when an authorized container runtime is available.
7. Commit only scoped files, push, inspect focused and protected hosted results,
   then merge once required checks pass. Preserve unrelated documentation drafts.
