import { z } from "zod";
import { accountScopedRequest, type AccountRequestScope } from "./account-scoped-request";
import { CustomerSignupInputContract } from "./customer-signup";

export type WorkspaceKind = z.infer<typeof CustomerSignupInputContract.shape.kind>;

const contextSchema = z.object({
  tenant_id: z.string().guid(),
  subject: z.string().min(1).max(200),
  kind: CustomerSignupInputContract.shape.kind,
});

export async function readWorkspaceContext(scope: AccountRequestScope, signal?: AbortSignal) {
  const context = contextSchema.parse(
    await accountScopedRequest(scope, "/workforce/workspace-context", signal),
  );
  if (
    context.tenant_id.toLowerCase() !== scope.tenantId.toLowerCase() ||
    context.subject !== scope.subject
  )
    throw new Error("Your workspace type could not be verified. Refresh before continuing.");
  return context;
}
