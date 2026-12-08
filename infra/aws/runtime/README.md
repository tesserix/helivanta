# AWS application runtime

This state owns Helivanta development compute, separate from persistent data and
the shared AWS foundation. The first resource is the private Global API Lambda;
owner API, Shell, activity functions, workflows and public edge migration remain
in the full [migration plan](../../../docs/superpowers/plans/2026-12-08-aws-development-migration.md).
No app is claimed deployed by these definitions.

The gateway uses the official Go Lambda streaming runtime on ARM64, an immutable
published `live` alias, IAM-only Function URL and verified foundation private
subnets. Its role can write only its own logs and invoke the one named owner
function through IAM-protected URLs. AWS's required ENI permissions are denied
when called by application code using the function's execution credentials.
There is no DB role, master secret, incoming network rule, anonymous permission,
new VPC/NAT, shared RDS lifecycle or Mark8ly resource in this state.

## Deployment prerequisites

Do not apply this stack before the owner API Lambda and its authenticated
credential-relay contract are implemented and tested. Signed upstream transport
alone is not complete owner authentication. `global_api_role_id` exports the
immutable IAM role identity required by `lambdahttp.NewOwner`; bind the owner to
this output, never to a caller header or a role-name prefix. Recreating the
gateway role changes this ID and requires reviewed owner configuration. Owner
session verification and restrictive URL/direct-invocation policies still apply.
The public CloudFront cookie/bearer
forwarding, dev identity and DNS acceptance must also pass before exposing traffic.
The existing owner binary still has migration and background-work startup paths
that cannot run on request-scoped Lambda credentials. These are explicit remaining
migration requirements, not permissions to use a development bypass.

The `AWS application migration` workflow builds the exact Go source commit with
`-tags lambda.norpc` for Linux ARM64 and packages `global-api-lambda.zip`, with its
hex SHA256 in the same artifact. Download and verify those files; never build or
substitute an unreviewed local binary. Supply that ZIP path/digest and the actual
IAM-protected Mumbai owner origin as Terraform inputs. There is no default
placeholder application package or owner URL.

The Function URL must remain `RESPONSE_STREAM`, matching the SDK response protocol.
Inbound bodies are bounded at 4 MiB decoded to fit the Lambda invocation envelope;
oversize or malformed input is refused before owner side effects. Private-file
uploads must use the approved owner-issued S3 transfer flow rather than treating
Lambda as an unrestricted file proxy. Binary response streaming and separate
Set-Cookie values are preserved; this does not yet establish live CloudFront parity.

Use the established `tesserix-development` profile, account `737498657979`, region
`ap-south-1`. Verify the identity before any live plan/apply. The remote state key
is `helivanta/development/runtime.tfstate` in the existing product state bucket.
No runtime state is initialized or applied against AWS by the offline tests.

## Offline checks

```sh
terraform -chdir=infra/aws/runtime init -backend=false -input=false -lockfile=readonly
terraform -chdir=infra/aws/runtime validate
terraform -chdir=infra/aws/runtime test
```

The test fixture is deliberately non-executable. Mock-provider assertions prove
account, subnet, artifact binding, concurrency and ingress-policy configuration;
they do not prove deployed networking, IAM authorization or application readiness.

Apply only a reviewed saved plan within the user's authorized dev scope after
the prerequisites pass. Production/GCP cutover, database migration, replacement,
deletion and data retirement remain separate named actions. Runtime teardown
must not delete retained files, keys, state, shared RDS or another product's data.
