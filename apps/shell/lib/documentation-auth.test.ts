import { expect, it, vi } from "vitest";
import { checkDocumentationSession } from "./documentation-auth";

it("refuses missing credentials without contacting the identity owner", async () => {
  const request = vi.fn();
  expect(await checkDocumentationSession(undefined, request)).toBe("unauthenticated");
  expect(request).not.toHaveBeenCalled();
});

it("admits only a current identity-owner verified subject and tenant", async () => {
  const request = vi.fn().mockResolvedValue(
    new Response(
      JSON.stringify({
        data: [],
        subject: "verified-reader",
        tenant_id: "11111111-1111-4111-8111-111111111111",
      }),
      { headers: { "Content-Type": "application/json" } },
    ),
  );
  expect(await checkDocumentationSession("signed.session.token", request)).toBe("valid");
  expect(request).toHaveBeenCalledWith(
    expect.stringMatching(/\/v1\/iam\/me\/permissions$/),
    expect.objectContaining({
      cache: "no-store",
      redirect: "error",
      headers: { Authorization: "Bearer signed.session.token" },
    }),
  );
});

it.each([401, 403])("refuses forged or revoked credentials when IAM returns %s", async (status) => {
  expect(
    await checkDocumentationSession(
      "forged.session.token",
      vi.fn().mockResolvedValue(new Response(null, { status })),
    ),
  ).toBe("unauthenticated");
});
it.each([
  new Response("upstream failure", { status: 503 }),
  new Response("<html>redirected login</html>", { headers: { "Content-Type": "text/html" } }),
  new Response(JSON.stringify({ data: [], subject: "reader" }), {
    headers: { "Content-Type": "application/json" },
  }),
  new Response("{".padEnd(70_000, "x"), { headers: { "Content-Type": "application/json" } }),
])("fails closed when the identity response is unavailable or invalid", async (response) => {
  expect(
    await checkDocumentationSession("signed.session.token", vi.fn().mockResolvedValue(response)),
  ).toBe("unavailable");
});
it("does not extend authority across a failed identity request", async () => {
  expect(
    await checkDocumentationSession(
      "signed.session.token",
      vi.fn().mockRejectedValue(new Error("network")),
    ),
  ).toBe("unavailable");
});
