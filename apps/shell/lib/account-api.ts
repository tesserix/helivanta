import { z } from "zod";
import { apiFetch, ApiError } from "@helivanta/api";

const identitySchema = z.object({ email: z.email(), name: z.string().max(240) }).strict();
export type AccountIdentity = z.infer<typeof identitySchema>;

export async function loadAccount(signal?: AbortSignal): Promise<AccountIdentity> {
  const response = await apiFetch<unknown>("/auth/account", {
    signal,
    cache: "no-store",
    redirect: "manual",
  });
  const identity = identitySchema.safeParse(response);
  if (!identity.success)
    throw new ApiError("invalid_response", "Your account is temporarily unavailable.", 502);
  return identity.data;
}
