# Development identity-only CloudFront site

Publishes only `dev.helivanta.app` using the existing issued certificate and
public delegated dev zone. Both Lambda origins require IAM and OAC signatures;
source-distribution/account conditions cover both URL and invoke permissions.
A/AAAA records wait for these permissions and never overwrite existing DNS.

The edge permits only login/account pages and the account OAuth/profile/logout
API paths. Clinical pages redirect to the account page; clinical API paths
return 404. The API prefix is removed before Global API routing, and the empty
sign-out POST receives the required Lambda OAC SHA256 payload header. Cookies,
queries and origin Host handling support the native OAuth callback; dynamic
HTML/API responses are never cached. Static Next chunks may be cached without
viewer cookies. No access logs containing OAuth query strings are enabled.

CloudFront OAC signs with an AWS service account, so the Function URL event's
`requestContext.accountId` can differ from the development resource account.
The gateway uses `lambdahttp.NewCloudFront`, which accepts consistent numeric
caller/IAM metadata. This metadata does not authorize requests: both Function URL
and function invocation remain IAM-only, with resource permissions scoped to this
distribution ARN and development source account. The account owner still requires
the immutable gateway role identity. Direct anonymous origins must return 403.
