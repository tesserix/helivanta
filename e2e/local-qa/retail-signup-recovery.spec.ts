import { createHash } from "node:crypto";
import { expect, test, type Page, type Route } from "@playwright/test";
import {
  completeNativeRetailOutlet,
  prepareNativeRetailSignup,
  startNativeRetailSignup,
} from "./support/retail-owner";

const origin = "http://helivanta.localhost:4301";

async function receiptBinding(page: Page) {
  const cookie = (await page.context().cookies(origin)).find(
    ({ name }) => name === "__Host-helivanta-signup",
  );
  return cookie ? createHash("sha256").update(cookie.value).digest("hex") : null;
}

test("RET01-02A: a lost committed signup response recovers the original retail workspace", async ({
  page,
  browser,
}, testInfo) => {
  await startNativeRetailSignup(page);
  const applicant = await prepareNativeRetailSignup(page);
  const originalBinding = await receiptBinding(page);
  expect(originalBinding, "Initial status must issue the private browser receipt").not.toBeNull();
  let signupPosts = 0;
  let newReceipts = 0;
  page.on("request", (request) => {
    if (request.method() !== "POST") return;
    const pathname = new URL(request.url()).pathname;
    if (pathname === "/api/v1/auth/signup") signupPosts++;
    if (pathname === "/api/v1/auth/signup/new") newReceipts++;
  });

  let committed!: (result: { status: number; state: string }) => void;
  let failed!: (error: Error) => void;
  const outcome = new Promise<{ status: number; state: string }>((resolve, reject) => {
    committed = resolve;
    failed = reject;
  });
  const loseResponse = async (route: Route) => {
    const request = route.request();
    if (request.method() !== "POST") return route.fallback();
    try {
      const url = new URL(request.url());
      if (url.origin !== origin || url.pathname !== "/api/v1/auth/signup")
        throw new Error("Response-loss test escaped the isolated signup boundary");
      // Node fetch has no browser cookie jar: aborting also loses Set-Cookie.
      const response = await fetch(url, {
        method: "POST",
        headers: await request.allHeaders(),
        body: request.postData(),
        redirect: "manual",
        signal: AbortSignal.timeout(45_000),
      });
      const receipt = await response.json();
      await route.abort("connectionreset");
      committed({ status: response.status, state: receipt.state });
    } catch {
      failed(new Error("Could not observe and drop the real isolated signup response"));
      await route.abort("failed").catch(() => undefined);
    }
  };
  await page.route("**/api/v1/auth/signup", loseResponse);
  try {
    const dropped = page.waitForEvent(
      "requestfailed",
      (request) =>
        request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/auth/signup",
    );
    await page.getByRole("button", { name: "Create workspace", exact: true }).click();
    const result = await outcome;
    expect(result.status).toBe(202);
    expect(["provisioning", "email_action_required"]).toContain(result.state);
    await dropped;
    expect(await receiptBinding(page)).toBe(originalBinding);
  } finally {
    await page.unroute("**/api/v1/auth/signup", loseResponse);
  }

  await page.reload();
  await expect(page.getByRole("heading", { name: "Check your email", exact: true })).toBeVisible();
  const recovered = await page.request.get("/api/v1/auth/signup");
  expect(recovered.status()).toBe(200);
  expect((await recovered.json()).state).toBe("email_action_required");
  await page.screenshot({ path: testInfo.outputPath("recovered-original-signup.png") });

  const unproved = await browser.newContext({ baseURL: origin });
  try {
    const hidden = await unproved.request.get("/api/v1/auth/signup");
    expect(hidden.status()).toBe(200);
    expect(await hidden.json()).toEqual({ state: "not_started" });
  } finally {
    await unproved.close();
  }

  const { scope } = await completeNativeRetailOutlet(page, applicant);
  expect(scope.subject).toBe(`owner-${scope.tenant}`);
  expect(signupPosts).toBe(1);
  expect(newReceipts).toBe(0);
  await page.screenshot({ path: testInfo.outputPath("original-pharmacy-and-outlet.png") });
});
