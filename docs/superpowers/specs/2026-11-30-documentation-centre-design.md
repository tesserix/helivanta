# Protected documentation centre

Issue: [#1931](https://github.com/tesserix/helivanta/issues/1931). Audience confirmed by the user: signed-in Helivanta users. This document describes the implemented design; validation and rollout evidence belong in the pull request.

## Reader and scope

The documentation centre lives at `/docs` in the existing Shell on the same domain. It has its own topic sidebar, reading column and article contents. The persistent workspace frame retains account switching, sign-out, session renewal, idle tracking and guarded navigation. Operational navigation is hidden while reading; Back to workspace returns to the dashboard. Help and documentation in the workspace header opens the centre, or the pharmacy introduction when reading from PharmaConnect.

The first publication contains 23 pharmacy articles, a glossary, 79 manual test procedures, transient search and protected printable PDF/blank CSV downloads. It covers ownership models, roles, setup, licences, catalogue, stock, receiving, low stock, stocktakes, barcode, counter sales, pricing, tax, payments, returns, reporting, supplier returns, Tally and known limits. It does not enable business capabilities, record test execution or provide clinical decisions.

Documentation distinguishes source implementation, dated deployment observations, current account availability and accepted workflows. A closed issue or a rendered route does not prove operational acceptance. Tests start NOT RUN and require actual evidence before PASS, FAIL or BLOCKED is recorded.

## Navigation and visual design

Desktop uses three levels: shared account header, topic sidebar, and a bounded reading column with section links at wide widths. On smaller screens the topic navigation and article contents use labelled native disclosure controls. Shared UI tokens, PageHeading, Panel, SelectControl and GuardedLink maintain visual and keyboard consistency. Shell owns the h1; reader titles are h2 and article sections h3. A skip link targets the reading content.

| Route                          | Content                                                   |
| ------------------------------ | --------------------------------------------------------- |
| `/docs`                        | Library home and suggested starting points                |
| `/docs/pharmacy`               | Pharmacy overview                                         |
| `/docs/pharmacy/:article`      | Allowlisted pharmacy topic                                |
| `/docs/pharmacy/tests`         | Searchable/filterable manual case library                 |
| `/docs/pharmacy/tests/:caseId` | Preconditions, steps, expected effects and adverse checks |
| `/docs/pharmacy/downloads`     | Download explanation and fixed files                      |
| `/docs/search`                 | In-memory search over protected server props              |
| `/docs/glossary`               | Domain vocabulary                                         |
| `/docs/downloads/:file`        | Authenticated fixed-file delivery                         |

Unknown modules, topics, cases and filenames return not-found after admission. No catch-all renderer, arbitrary filesystem path or user-selected remote URL is accepted. All reader pages are canonically classified baseline, independently of the feature described. An unavailable pharmacy feature must not hide its explanation.

## Verified access

Cookie presence is only an initial middleware check. The docs layout and **each individual page** call the server session guard before returning any content, including search entries. The latter is necessary because layouts and pages can render in parallel. Downloads independently check the session before resolving an allowlisted artifact.

The guard reads the HttpOnly `helivanta_session` cookie server-side and verifies it through Global API `GET /v1/iam/me/permissions`. It validates a bounded JSON response with subject, tenant and permissions. IAM retains session validity, revocation and current membership authority. A missing credential or IAM 401/403 redirects pages to login and gives downloads 401. Dependency failures, malformed responses and timeouts fail closed; the reader shows a safe error boundary, and files return 503. No bearer value reaches a client prop, log or error.

This is a narrowly scoped server route-admission use of the existing Global API identity endpoint. It does not create a browser credential path, product bypass or another identity master. The request uses no-store, a five-second timeout, no redirects and a 64 KiB response limit. React request memoization shares verification within a server render, with no persistent session cache.

Middleware and response headers mark docs private/no-store/noindex, including redirects, Flight requests and download refusals. Content stays in server-only modules. Search entries reach the browser only after verification; there is no public index file or content import in a client bundle. Files are outside public assets and are explicitly traced into the standalone Shell output.

Source code is in a public repository. This access boundary protects runtime delivery; publication must still exclude private records, credentials, deployment inventories and operational contacts. An authorised downloaded copy cannot be remotely revoked and must be stored securely by its recipient.

## Search and contextual workspace links

Search uses no service or new API. The server creates article and case summaries after admission; the client keeps the query in memory. It does not put queries in URLs, storage, analytics or network requests. Exact case IDs rank first, followed by title/text matches, with pharmacy synonyms, a 200-character input and at most 20 results. The publication is bounded to 500 entries and a 1 MiB index.

Contextual workspace links use the existing canonical zone and release registries. They wait for an actual permissions query, reject an identity mismatch or query error, and require an account-bound current release snapshot. Cached local permission placeholders do not establish availability. Alternative permissions are respected. Destination APIs still enforce current tenant, outlet, employment, duty and operation-specific authority.

## Content and exports

`apps/shell/content/docs/pharmacy.json` owns the publication. Articles include stable slugs, summaries, owner, version, review date, jurisdiction, models, related topics, sections and optional existing app destinations. Cases retain their IDs, actors, models, workflow, execution mode, prerequisites, steps, expected screens/effects and adverse checks. React renders plain escaped text; no Markdown/HTML parser or executable content is introduced.

`uv run scripts/generate-documentation.py` uses pinned ReportLab to generate the customer PDF and blank 79-row CSV. A manifest records content version, source SHA-256 and file sizes/checksums. `node scripts/verify-documentation.mjs` checks counts, unique IDs, references, app destinations, bounds, private operational markers and artifact consistency. The download handler verifies bytes and hash against its fixed manifest before returning a complete attachment.

Content ownership is pharmacy/product, with finance and qualified clinical/regulatory review where consequential. This implementation does not fabricate named appointments or certify legal/clinical acceptance. Material unresolved pharmacy capabilities are described explicitly in the limitations and availability articles. Historic observations are dated, not presented as live release policy.

## Acceptance and release

Focused tests cover all server entry points, missing/rejected sessions, dependency failure, file allowlisting, exact artifact checksums, search, filters, article anchors and contextual destination refusal. Shared shell tests protect the existing account/session behavior. The Documentation acceptance workflow builds the production Shell and exercises its standalone artifact against controlled IAM responses, including HTML/Flight refusal, search/detail/reload, feature-off guidance, mobile layout and traced downloads. Controlled identities do not prove real production sign-in.

No local app, database or container is started. Hosted CI supplies the production build and browser execution. Required protected repository checks must pass before merge. Production rollout must use the existing authorised release process; merge, deployment and real-account browser acceptance are separate evidence. No database migration or business release-flag activation is introduced.
