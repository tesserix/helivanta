# Identity-only development release

The owner selected **ship sign-in first**. This deployment serves Cognito/Google
sign-in and the person's own account display. Hospital provisioning and clinical
workflows remain disabled. The clinical session/credential owners are not
replaced with fabricated provider roles or profiles.

`cmd/account-api-lambda` has no owner/system pool, migration, workflow, NATS,
OpenFGA, Kubernetes or OpenBao startup. It uses the existing app-only credential
and one bounded connection to the shared development RDS/VPC. The existing IAM
OAuth replay table stores only consumed state hashes. No schema change is
needed for account sign-in.

Account cookies are separate `__Host-` Secure/HttpOnly/Lax cookies. Validated
Cognito ID tokens and matching provider UserInfo identify the subject; display
attributes are not staff/contact authority. Provider SSO is accepted without
claiming fresh password or MFA evidence. Neither IdP groups nor tenant claims
mint a clinical session. PKCE, encrypted state/nonce, a ten-minute state lifetime
and database-backed one-time consumption protect the callback. Logout revokes
the native refresh-token family before the provider logout navigation; a failed
revocation leaves a retry while clearing local identity/access cookies.

Delivery stages, all development account `737498657979` in `ap-south-1`:

1. `account-bootstrap`: private immutable ECR and retained secret metadata.
   Initialize the new key once without putting its value in Terraform state;
   never rotate an existing version implicitly.
2. `account-backend`: IAM-only account owner and Global API aliases, each with
   concurrency one, 256 MiB, existing private networking and no provisioned
   capacity. Only the account owner can read the app credential and state key.
3. Build `Dockerfile.shell --target lambda` from reviewed source. The default
   non-Lambda target remains unchanged. Deploy the frontend on the same shared
   network using an immutable ECR digest.
4. Attach both public origins through CloudFront OAC, the issued dev TLS
   certificate and authoritative dev-zone A/AAAA aliases. Direct origins must
   refuse anonymous requests; the owner additionally verifies the exact Global
   API execution role.

The frontend uses the shared API client/query/mutation and error components;
account mode disables legacy session renewal and excludes clinical pages. No
personal Google login or real email delivery is performed by deployment probes.
A Google redirect or passing fixture is not evidence of a completed human login.
