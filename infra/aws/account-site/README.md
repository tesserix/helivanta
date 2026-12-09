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
