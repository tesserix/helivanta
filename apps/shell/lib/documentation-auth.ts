import { globalApiURL } from "./global-api-url";

const API_URL = globalApiURL(process.env.API_URL, process.env.NODE_ENV === "production");
const MAX_BYTES = 64 * 1024;

export async function checkDocumentationSession(
  session: string | undefined,
  request: typeof fetch = fetch,
): Promise<"valid" | "unauthenticated" | "unavailable"> {
  if (!session || session.length > 16_384 || /[\s;]/.test(session)) return "unauthenticated";
  try {
    // A cookie is only a credential; IAM rechecks signature, revocation and current membership.
    const response = await request(`${API_URL}/v1/iam/me/permissions`, {
      headers: { Authorization: `Bearer ${session}` },
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(5000),
    });
    if (response.status === 401 || response.status === 403) return "unauthenticated";
    if (!response.ok || !response.headers.get("content-type")?.includes("application/json"))
      return "unavailable";
    const reader = response.body?.getReader();
    if (!reader) return "unavailable";
    let length = 0;
    let text = "";
    const decoder = new TextDecoder();
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        length += value.byteLength;
        if (length > MAX_BYTES) return "unavailable";
        text += decoder.decode(value, { stream: true });
      }
      text += decoder.decode();
    } finally {
      await reader.cancel();
    }
    const identity: unknown = JSON.parse(text);
    if (!identity || typeof identity !== "object") return "unavailable";
    const value = identity as Record<string, unknown>;
    return typeof value.subject === "string" &&
      value.subject.length > 0 &&
      value.subject.length <= 256 &&
      typeof value.tenant_id === "string" &&
      /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(
        value.tenant_id,
      ) &&
      Array.isArray(value.data) &&
      value.data.every((permission) => typeof permission === "string")
      ? "valid"
      : "unavailable";
  } catch {
    return "unavailable";
  }
}
