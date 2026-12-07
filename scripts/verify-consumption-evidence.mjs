import { chromium, expect } from "@playwright/test";

let material = "";
for await (const chunk of process.stdin) material += chunk;
const fixture = JSON.parse(material);
const browser = await chromium.launch({ headless: true });
const context = await browser.newContext({ viewport: { width: 1280, height: 1000 } });
try {
  await context.addCookies([
    { name: "helivanta_session", value: fixture.tokens.reader, url: fixture.app_url },
  ]);
  const reads = [];
  await context.route("**/api/**", async (route) => {
    const request = route.request();
    const incoming = new URL(request.url());
    const path = incoming.pathname.replace(/^\/api/, "") + incoming.search;
    const response = await route.fetch({
      url: fixture.gateway_url + path,
      headers: { ...request.headers(), authorization: `Bearer ${fixture.tokens.reader}` },
    });
    if (path.includes("/consumption?"))
      reads.push({ status: response.status(), body: await response.json() });
    await route.fulfill({ response });
  });
  const page = await context.newPage();
  const capture = (view) =>
    page.screenshot({ path: `/tmp/helivanta-consumption-${fixture.ownership}-${view}.png` });
  page.setDefaultTimeout(20_000);
  await page.goto(
    `${fixture.app_url}/pharmacy/low-stock?pharmacy=${fixture.pharmacy}&outlet=${fixture.outlet}`,
  );
  const trigger = page.getByRole("button", {
    name: "Review sales and returns for TEST Amoxicillin",
    exact: true,
  });
  await trigger.click();
  const evidence = page.getByRole("region", { name: "Recorded sales and returns", exact: true });
  await expect(
    evidence.getByText(
      "No sale, customer-return or supplier-dispatch stock movements were recorded in this period.",
      { exact: true },
    ),
  ).toBeVisible();
  await expect(evidence.getByText("0 capsule", { exact: true })).toHaveCount(3);
  await expect(
    evidence.getByRole("heading", { name: "Recorded sales and returns", exact: true }),
  ).toBeFocused();
  expect(reads.length).toBeGreaterThan(0);
  expect(reads[0]).toMatchObject({
    status: 200,
    body: {
      product: { id: fixture.product, outlet_id: fixture.outlet },
      sale_units: "0",
      customer_return_units: "0",
      supplier_dispatch_units: "0",
      movement_count: 0,
    },
  });
  await evidence.getByLabel("From date", { exact: true }).fill("");
  await expect(evidence.getByText("0 capsule", { exact: true })).toHaveCount(0);
  await evidence.getByRole("button", { name: "View recorded evidence", exact: true }).click();
  await expect(evidence.getByRole("alert")).toBeVisible();
  await evidence.getByLabel("From date", { exact: true }).fill(reads[0].body.from_date);
  await evidence.getByRole("button", { name: "View recorded evidence", exact: true }).click();
  await expect(evidence.getByText("0 capsule", { exact: true })).toHaveCount(3);
  await evidence.getByText(/^Window:/).scrollIntoViewIfNeeded();
  await expect(evidence.locator("dl")).toBeInViewport({ ratio: 1 });
  await expect(evidence.getByText(/^Window:/)).toBeInViewport({ ratio: 1 });
  await capture("desktop-totals");
  await evidence.getByRole("button", { name: "Close evidence", exact: true }).click();
  await expect(evidence).toHaveCount(0);
  await expect(trigger).toBeFocused();
  await page.setViewportSize({ width: 390, height: 844 });
  await trigger.click();
  await expect(
    evidence.getByRole("heading", { name: "Recorded sales and returns", exact: true }),
  ).toBeVisible();
  await evidence.getByLabel("From date", { exact: true }).scrollIntoViewIfNeeded();
  for (const control of [
    evidence.getByLabel("From date", { exact: true }),
    evidence.getByLabel("Through date", { exact: true }),
    evidence.getByRole("button", { name: "View recorded evidence", exact: true }),
  ]) {
    await expect(control).toBeInViewport({ ratio: 1 });
  }
  await capture("mobile-dates");
  await expect(evidence.getByText("0 capsule", { exact: true })).toHaveCount(3);
  await evidence.getByText(/^Window:/).scrollIntoViewIfNeeded();
  await expect(evidence.locator("dl")).toBeInViewport({ ratio: 1 });
  await expect(evidence.getByText(/^Window:/)).toBeInViewport({ ratio: 1 });
  for (let index = 0; index < 3; index++)
    await expect(evidence.getByText("0 capsule", { exact: true }).nth(index)).toBeInViewport({
      ratio: 1,
    });
  for (const value of [fixture.tenant_id, fixture.pharmacy, fixture.outlet, fixture.product])
    await expect(page.locator("body")).not.toContainText(value, { useInnerText: true });
  await capture("mobile-totals");
  console.log(
    `${fixture.ownership}: actual Global API evidence, exact quantities, period editing, validation, focus and narrow-screen rendering passed; no purchase commitment created.`,
  );
} finally {
  await context.close();
  await browser.close();
}
