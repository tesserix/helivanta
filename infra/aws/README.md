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

The first slice defines private RDS Postgres 17, isolated runtime/database
security groups, separate quarantine/released/exports S3 buckets, rotating
storage encryption and immutable encrypted ECR repositories. RDS owns its master
password in Secrets Manager; Terraform never supplies or reads the password.
The master secret reference is for operators/migration only. Workload DB roles,
IAM database connection refresh, schema and release/authorization tables arrive
in reviewed application slices. No existing data or secret is copied here.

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

## First apply sequence

No apply has been executed. These are operator instructions after commit/push,
hosted validation and review of the actual account-specific plan and costs.
Preserve the public repository and obtain any required named live-action approvals.

1. Authenticate and verify the account:

   ```sh
   aws sso login --profile tesserix-development
   aws sts get-caller-identity --profile tesserix-development
   export AWS_PROFILE=tesserix-development
   umask 077
   ```

2. Initialize `bootstrap/`, create a saved plan, inspect it and apply that exact
   reviewed plan. Its initial state is local (as with foundation bootstrap) and
   must be protected until migrated. It contains resource metadata, not generated
   password values.

   ```sh
   terraform -chdir=infra/aws/bootstrap init -input=false
   terraform -chdir=infra/aws/bootstrap plan -out=bootstrap.tfplan
   terraform -chdir=infra/aws/bootstrap show bootstrap.tfplan
   terraform -chdir=infra/aws/bootstrap apply bootstrap.tfplan
   ```

3. Capture a protected local state backup outside the repository. Promote
   `bootstrap/backend.tf.example` to `bootstrap/backend.tf` in the owning branch,
   review/commit this backend configuration, then migrate the local state to S3.
   Use the key ARN from Terraform output; it is a reference, not a secret. Keep
   that ARN in the operator's backend configuration for later `init` operations.
   Do not disable encryption or discard the only state copy.

   ```sh
   terraform -chdir=infra/aws/bootstrap output state_kms_key_arn
   terraform -chdir=infra/aws/bootstrap init -migrate-state \
     -backend-config='kms_key_id=<state_kms_key_arn>'
   ```

4. Initialize the data/platform stack with the same state bucket and key ARN,
   inspect a saved plan and apply only its reviewed contents:

   ```sh
   terraform -chdir=infra/aws/development init \
     -backend-config='bucket=helivanta-development-tfstate-737498657979' \
     -backend-config='kms_key_id=<state_kms_key_arn>'
   terraform -chdir=infra/aws/development plan -out=platform.tfplan
   terraform -chdir=infra/aws/development show platform.tfplan
   terraform -chdir=infra/aws/development apply platform.tfplan
   ```

5. Record created resources, state location, costs and checks in the runbook.
   Verify private/encrypted RDS, enforced TLS, versioning, public access blocks,
   exact KMS keys, security-group ingress and backend locking in AWS. A fresh
   instance is not permission to execute database schema changes. Keep schema
   setup and synthetic data seeding separately reviewed and approved.

There is no automatic apply workflow and no authorization to reuse Mark8ly's
administrator deploy role. Add a Helivanta-specific OIDC deployment role with
reviewed resource scope and environment restrictions before CI can apply.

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
