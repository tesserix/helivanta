# AWS development account release — 2026-12-09

The approved sign-in-first milestone is deployed at https://dev.helivanta.app.
The frontend image is from `07b75868`; the clean gateway artifact is from
`1343aa72`, including the CloudFront service signing identity fix in `a2f80614`. The account backend retains the verified
identity-only release. Terraform owns the frontend, gateway/account backends,
CloudFront, origin permissions, and delegated development DNS aliases.

## Verified public behavior

- HTTPS login and its static asset return 200; CSP and HSTS are present.
- Root redirects to login; clinical pages redirect to the account page.
- API readiness returns 200; signed-out account lookup returns 401.
- Clinical API requests return 404 at the edge.
- OAuth start returns a PKCE/nonce redirect and secure host-only handshake cookie;
  Cognito redirects a fresh no-cookie request to Google.
- Same-origin empty-body sign-out POST returns 200 across CloudFront and both
  signed Lambda hops.
- Anonymous direct requests to all three Function URL origins return 403.
- Cognito MFA is OFF. No personal Google sign-in or real email test was performed.
- Public DNS-over-HTTPS returns both A and AAAA records; IPv4 HTTPS login returns
  200 with hostname verification. A local resolver retained a negative A response
  from before DNS publication during verification; it subsequently resolved A
  records successfully.
- Frontend, site, and backend post-deployment Terraform plans show no drift.

CloudFront OAC uses an AWS service signing account, not the development resource
account. `NewCloudFront` accepts consistent numeric IAM caller metadata; AWS's
IAM-only Function URL and invocation policies remain the authorization boundary
and are scoped to this distribution ARN/source account. The account owner still
requires the immutable gateway workload role. No anonymous origin was enabled.

## Scope and remaining acceptance

This release displays Cognito account identity only. Hospital provisioning,
clinical sessions/workflows, event consumers, and scheduled outbox publication
remain disabled pending their AWS integrations. The shared development VPC/RDS
are reused; no new VPC, database, NAT, or provisioned Lambda concurrency was added.
A full interactive Google callback/account/sign-out acceptance test remains
unverified because personal sign-in was excluded. Desktop browser attachment was
unavailable; public HTTP checks are not a visual/browser acceptance claim.

GCP cleanup is a separate unfinished item: two nonempty quarantine/released
buckets require object permissions that were not approved to widen. Do not claim
complete GCP removal or recreate retired GKE workloads to finish this release.

Private plans, apply output, artifact digests, and sanitized probes are retained
outside Git in the operator's `tesserix-parallel-dev/2026-12-09` state directories.
No secret values or user records belong in this handoff or release evidence.

## Change validation

- `go test -race ./internal/lambdahttp ./cmd/global-api-lambda`: passed.
- `go vet ./internal/lambdahttp ./cmd/global-api-lambda ./internal/globalapi`: passed.
- `go build ./cmd/global-api-lambda`: passed, followed by the clean ARM64 build.
- `golangci-lint run ./internal/lambdahttp/... ./cmd/global-api-lambda/... ./internal/globalapi/...`:
  zero issues.
- The initial broader `globalapi` test attempt lacked the Docker socket and
  failed at test-container startup. A rerun uses the explicitly configured
  Colima socket timed out after ten minutes in the pre-existing clinical scenario
  `TestPreEmploymentPersonReviewPreservesInactiveJoiner/activation_identity_restore`.
  It is not a passing clinical-suite result; those flows remain excluded from
  this release. No assertion failed before the timeout.
- All infrastructure, image, and application migration CI workflows for the
  gateway fix (`a2f80614`) passed.
- Final public probes also verify foreign-origin sign-out rejection (403), GET
  sign-out refusal (404), and invalid callback redirection to login (303).
