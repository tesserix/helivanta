import { chromium, expect } from "@playwright/test";
let material = "";
for await (const chunk of process.stdin) material += chunk;
const f = JSON.parse(material);
const origin = new URL(f.app_url);
if (origin.protocol !== "http:" || !["127.0.0.1", "localhost"].includes(origin.hostname))
  throw new Error("A disposable loopback shell is required");
const browser = await chromium.launch({ headless: true });
const contexts = [];
let indent, sale;
let lostRaise = false;
const raiseAttempts = [];
const responses = [];
const pageErrors = [];
try {
  async function open(actor, path) {
    const account = f.accounts[actor];
    const context = await browser.newContext({ viewport: { width: 1440, height: 1100 } });
    contexts.push(context);
    await context.addCookies([{ name: "helivanta_session", value: account.token, url: f.app_url }]);
    await context.route("**/api/**", async (route) => {
      const req = route.request();
      const url = new URL(req.url());
      const target = f.gateway_url + url.pathname.replace(/^\/api/, "") + url.search;
      if (
        actor === "requester" &&
        req.method() === "PUT" &&
        /\/ward-indents\/[0-9a-f-]{36}$/.test(url.pathname)
      )
        raiseAttempts.push({ path: url.pathname, input: req.postDataJSON() });
      const headers = req.headers();
      const expected = {
        "x-helivanta-expected-tenant": f.tenant_id,
        "x-helivanta-expected-subject": account.subject,
      };
      for (const [name, value] of Object.entries(expected)) {
        if (
          ((actor === "requester" && req.method() === "PUT") || headers[name]) &&
          headers[name] !== value
        )
          throw new Error(`Unexpected account binding in ${name}`);
      }
      const response = await route.fetch({
        url: target,
        headers: { ...headers, authorization: `Bearer ${account.token}` },
      });
      responses.push({ actor, path: url.pathname, status: response.status() });
      if (response.ok() && req.method() === "PUT") {
        if (/\/ward-indents\/[0-9a-f-]{36}$/.test(url.pathname))
          indent = (await response.json()).id;
        if (/\/sales\/[0-9a-f-]{36}$/.test(url.pathname)) sale = (await response.json()).id;
      }
      if (
        actor === "requester" &&
        response.ok() &&
        req.method() === "PUT" &&
        /\/ward-indents\/[0-9a-f-]{36}$/.test(url.pathname) &&
        !lostRaise
      ) {
        lostRaise = true;
        await route.abort("connectionreset");
        return;
      }
      await route.fulfill({ response });
    });
    const page = await context.newPage();
    page.setDefaultTimeout(30000);
    page.on("pageerror", (error) => pageErrors.push({ actor, message: error.message }));
    await page.goto(f.app_url + path);
    return page;
  }
  const ward = await open("requester", "/pharmacy/ward-indent-requests");
  const choices = await ward
    .context()
    .request.get(`${f.gateway_url}/v1/iam/me/hospital-ward-indent-scopes?limit=20`, {
      headers: {
        authorization: `Bearer ${f.accounts.requester.token}`,
        "X-Helivanta-Expected-Tenant": f.tenant_id,
        "X-Helivanta-Expected-Subject": f.accounts.requester.subject,
      },
    });
  expect(choices.status(), await choices.text()).toBe(200);
  const choice = (await choices.json()).data.find(
    (s) =>
      s.hospital_id === f.hospital &&
      s.department_id === f.department &&
      s.assigned_permissions.includes("pharmacy.indent.raise"),
  );
  expect(choice).toBeTruthy();
  await ward
    .getByRole("button", {
      name: `${choice.hospital_name} · ${choice.department_name}`,
      exact: true,
    })
    .click();
  await ward
    .getByRole("button", { name: "Synthetic ward pharmacy · Synthetic ward outlet", exact: true })
    .click();
  await ward.getByLabel("Room", { exact: true }).fill("SYN-R");
  await ward.getByLabel("Bed", { exact: true }).fill("SYN-B");
  await ward.getByRole("button", { name: "Find patient", exact: true }).click();
  await ward.getByRole("button", { name: /^Add / }).first().click();
  await ward.getByLabel(/^Units for /).fill("5");
  await ward.getByRole("button", { name: "Raise indent", exact: true }).click();
  await expect(ward.getByLabel(/^Units for /)).toBeDisabled();
  await ward.getByRole("button", { name: "Retry original indent", exact: true }).click();
  await expect(ward.getByText("Indent raised", { exact: true })).toBeVisible();
  expect(raiseAttempts).toHaveLength(2);
  expect(raiseAttempts[1]).toEqual(raiseAttempts[0]);
  await expect.poll(() => indent).toBeTruthy();
  const query = new URLSearchParams({ pharmacy: f.pharmacy, outlet: f.outlet });
  const pharmacist = await open("pharmacist", `/pharmacy/ward-indents?${query}`);
  await pharmacist
    .getByRole("button", {
      name: new RegExp(`${choice.hospital_name} · ${choice.department_name}`),
    })
    .click();
  await pharmacist.getByRole("link", { name: "Issue at the counter", exact: true }).click();
  await pharmacist.getByRole("combobox", { name: "Product", exact: true }).click();
  await pharmacist.getByRole("option").filter({ hasText: "TEST-AMOX-500" }).click();
  await pharmacist.getByLabel("Units", { exact: true }).fill("2");
  await pharmacist.getByRole("button", { name: "Add to basket", exact: true }).click();
  await pharmacist.getByRole("button", { name: "Price basket", exact: true }).click();
  await expect(pharmacist.getByText(/Issuing a ward indent for room SYN-R/)).toBeVisible();
  await pharmacist.getByRole("button", { name: "Post sale", exact: true }).click();
  await expect(pharmacist.getByRole("heading", { name: /^Tax invoice / })).toBeVisible();
  expect(sale).toBeTruthy();
  await pharmacist.goto(`${f.app_url}/pharmacy/ward-indents?${query}`);
  await pharmacist
    .getByRole("button", {
      name: new RegExp(`${choice.hospital_name} · ${choice.department_name}`),
    })
    .click();
  await pharmacist.getByRole("link", { name: /^Return from / }).click();
  await expect(pharmacist.getByRole("heading", { name: /^Return from / })).toBeVisible();
  await pharmacist.getByLabel("Units returned on line 1", { exact: true }).fill("1");
  await pharmacist.getByRole("combobox", { name: "Quarantine location", exact: true }).click();
  await pharmacist
    .getByRole("option", { name: "TEST-WARD-Q · TEST Ward quarantine", exact: true })
    .click();
  await pharmacist.getByLabel("Refunded to", { exact: true }).fill("TEST Ward custodian");
  await pharmacist.getByLabel("Their address", { exact: true }).fill("TEST Ward desk");
  await pharmacist.getByLabel("Reason", { exact: true }).fill("TEST unused medicine returned");
  await pharmacist.getByRole("button", { name: "Issue credit note", exact: true }).click();
  await expect(pharmacist.getByRole("heading", { name: /^Credit note / })).toBeVisible();
  await ward.reload();
  await ward
    .getByRole("button", {
      name: `${choice.hospital_name} · ${choice.department_name}`,
      exact: true,
    })
    .click();
  await ward
    .getByRole("button", { name: "Synthetic ward pharmacy · Synthetic ward outlet", exact: true })
    .click();
  await ward
    .getByRole("listitem")
    .filter({ hasText: / · open/ })
    .getByRole("button", { name: "View balances for room SYN-R, bed SYN-B", exact: true })
    .click();
  const balances = ward.getByRole("region", { name: "Indent balances", exact: true });
  for (const value of ["5", "2", "1", "3"])
    await expect(balances.getByRole("cell", { name: value, exact: true })).toBeVisible();
  await expect(balances.getByRole("button", { name: "Cancel indent" })).toHaveCount(0);
  process.stdout.write(JSON.stringify({ indent_id: indent, sale_id: sale }) + "\n");
} catch (error) {
  for (const context of contexts) {
    for (const page of context.pages()) {
      const text = await page
        .locator("body")
        .innerText({ timeout: 3000 })
        .catch(() => "Page unavailable");
      console.error(JSON.stringify({ url: page.url(), text: text.slice(0, 6000) }));
    }
  }
  console.error(
    JSON.stringify({ responses: responses.slice(-40), pageErrors: pageErrors.slice(-10) }),
  );
  throw error;
} finally {
  await Promise.all(contexts.map((context) => context.close()));
  await browser.close();
}
