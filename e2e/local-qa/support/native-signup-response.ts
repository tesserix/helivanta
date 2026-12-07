export const nativeSignupResponseCodes = [
  "zitadel_unavailable",
  "upstream_unavailable",
  "upstream_timeout",
  "auth_request_invalid",
  "internal_error",
  "unclassified",
] as const;
export function nativeSignupResponseCode(raw: unknown): (typeof nativeSignupResponseCodes)[number] {
  if (typeof raw !== "string" || raw.length > 8192 || new TextEncoder().encode(raw).length > 8192)
    return "unclassified";
  try {
    const body: unknown = JSON.parse(raw);
    if (!body || typeof body !== "object" || Array.isArray(body)) return "unclassified";
    const code = (body as { error?: unknown }).error;
    return nativeSignupResponseCodes.find((known) => known === code) ?? "unclassified";
  } catch {
    return "unclassified";
  }
}
