# Helivanta AWS infrastructure

Helivanta-only Terraform resources for development account `737498657979`,
Mumbai (`ap-south-1`). [Design](../../docs/superpowers/specs/2026-12-08-aws-development-migration.md),
[implementation plan](../../docs/superpowers/plans/2026-12-08-aws-development-migration.md)
and [operational runbook](../../docs/aws-migration.md) describe the complete migration.

| Directory         | Ownership                                                        | State key                                                         |
| ----------------- | ---------------------------------------------------------------- | ----------------------------------------------------------------- |
| `bootstrap/`      | Product-specific encrypted, versioned Terraform state bucket/key | `helivanta/development/bootstrap.tfstate` after initial bootstrap |
| `development/`    | Persistent Helivanta data/artifact prerequisites                 | `helivanta/development/platform.tfstate`                          |
| Future `runtime/` | Reviewed Lambda, workflows, queues, scanner and edge integration | `helivanta/development/runtime.tfstate`                           |

These states never include Mark8ly or the shared VPC/NAT/DNS foundation. The
platform reads only the two `/platform/network/*` SSM metadata parameters. It
creates no VPC or NAT, modifies no shared resource, and grants no runtime public
ingress. Public dev DNS belongs in a Helivanta-specific foundation stack.

The first slice provisions private RDS Postgres 17, isolated runtime/database
security groups, separate quarantine/released/exports S3 buckets, rotating
storage encryption and immutable encrypted ECR repositories. RDS owns its master
password in Secrets Manager; Terraform never supplies or reads the password.
The master secret reference is for operators/migration only. Workload DB roles,
IAM database connection refresh, schema and release/authorization tables arrive
in reviewed application slices. No existing data or secret is copied here.

## Shared dev RDS target and retained legacy instance

The user selected one foundation-owned RDS for all dev products after this stack
was initially applied. See the [consolidation decision and current status](../../docs/aws-shared-development-rds.md).
Keep separate logical databases and credentials. The existing Mark8ly instance
is the preferred survivor; foundation adoption and Helivanta client wiring are
not implemented yet. This stack temporarily retains its old instance only until
explicitly approved retirement. An instance lookup/physical-ID guard prevents
recreating it after removal or silently managing a replacement. A fresh dev
product deployment must consume the shared service instead. The guard must be
removed with the legacy resources in the approved retirement change.

Do not destroy the current RDS, transfer ownership, create roles/databases or
rotate credentials from this decision alone. The shared instance's lifecycle
and state stay outside any individual product teardown. The resource counts
and initial-apply instructions below describe the historical foundation slice,
not permission to create another per-product dev RDS.

## Offline infrastructure checks

These validate Terraform schemas and controls. Tests use an explicit mock AWS
provider and never apply live resources. They do not establish application or
live database acceptance.

```sh
terraform fmt -check -recursive infra/aws
terraform -chdir=infra/aws/bootstrap init -backend=false -input=false
terraform -chdir=infra/aws/bootstrap validate
terraform -chdir=infra/aws/bootstrap test
terraform -chdir=infra/aws/development init -backend=false -input=false
terraform -chdir=infra/aws/development validate
terraform -chdir=infra/aws/development test
```

The `AWS infrastructure` workflow runs these focused checks without AWS
credentials or OIDC write permissions. Application builds/services are not run
locally; application migration validation belongs in hosted CI.

## Existing state and reviewed changes

The product state bucket was created on 2026-12-08 and bootstrap state was copied
into its encrypted, versioned S3 backend. Both stacks now have their exact
backend bucket/key/KMS reference committed. A protected pre-move backup is at
`~/.local/state/helivanta-aws/2026-12-08-bootstrap/` on the operator workstation;
it is never committed. Remote state is the active authority. Do not bootstrap a
second local state over these existing resources.

For normal inspection or a new reviewed change:

```sh
aws sso login --profile tesserix-development
aws sts get-caller-identity --profile tesserix-development
export AWS_PROFILE=tesserix-development
umask 077
terraform -chdir=infra/aws/bootstrap init -input=false -lockfile=readonly
terraform -chdir=infra/aws/development init -input=false -lockfile=readonly
terraform -chdir=infra/aws/development plan -out=platform.tfplan
terraform -chdir=infra/aws/development show platform.tfplan
```

After the source is committed/pushed, its hosted checks pass and the exact
account-specific changes/costs have been reviewed, apply that saved plan within
the user's authorized scope. Obtain named approval for migrations, deletion,
replacement, production actions or other hard-to-recover changes as required
by `AGENTS.md`. Never use `-target` to hide unrelated changes from review.

```sh
terraform -chdir=infra/aws/development apply platform.tfplan
```

Inspect state encryption/locking, private RDS, enforced TLS, versioning, public
access blocks, exact KMS keys and security-group ingress in AWS. A database
resource is not evidence of application schemas, DB-role compatibility, correct
RLS, functioning backups/restores or a working app. Keep schema setup and
synthetic data seeding separately reviewed and approved. Never supply the
master secret to the HTTP runtime.

The source has no automatic apply workflow and no authorization to reuse
Mark8ly's administrator deploy role. Add a Helivanta-specific OIDC deployment
role with reviewed resource scope and environment restrictions before CI can
apply. Initial empty-state creation and state recovery require their own
reviewed procedure; never discard the only state copy or disable encryption.

## Rebuild and teardown

Rebuild runtime independently from the persistent stack once its application
slice is implemented. A future runtime destroy must first drain/reconcile
accepted commands, queue work and active workflows; retain replay evidence.

Persistent resources have Terraform deletion guards, RDS deletion protection,
a final-snapshot requirement and nonempty-bucket protection. Do not remove
these to make a general `terraform destroy` succeed. A full Helivanta data reset
requires named approval, verified encrypted snapshots and version/key recovery
records, and a reviewed change to those guards before a separate destroy plan.
State bootstrap stays retained. No teardown may include Mark8ly, production or
the foundation VPC/NAT. This separation permits a controlled complete rebuild
without a combined all-products Terraform state.
