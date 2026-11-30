import "server-only";
import { cache } from "react";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { checkDocumentationSession } from "./documentation-auth";

export const documentationSession = cache(async () => {
  const jar = await cookies();
  return checkDocumentationSession(jar.get("helivanta_session")?.value);
});

export async function requireDocumentationSession() {
  const status = await documentationSession();
  if (status === "unauthenticated") redirect("/login");
  if (status !== "valid") throw new Error("documentation_identity_unavailable");
}

export const DOCUMENTATION_HEADERS = {
  "Cache-Control": "private, no-store, max-age=0",
  "X-Content-Type-Options": "nosniff",
  "X-Robots-Tag": "noindex, nofollow",
};

export async function documentationRefusal(): Promise<Response | null> {
  const status = await documentationSession();
  if (status === "valid") return null;
  return Response.json(
    {
      error: status === "unauthenticated" ? "unauthenticated" : "documentation_unavailable",
      message: "Sign in or try again when account verification is available.",
    },
    {
      status: status === "unauthenticated" ? 401 : 503,
      headers: DOCUMENTATION_HEADERS,
    },
  );
}
