import { expect, test, type Page } from "@playwright/test";
import type { PharmacyProduct } from "@helivanta/api";
import { CatalogueSearchResultContract } from "@helivanta/api/stock-product-contract";
import { api, freshOutlet } from "./support/pharmacy";

async function choose(page: Page, label: string, option: string) {
  await page.getByRole("combobox", { name: label, exact: true }).click();
  await page.getByRole("option", { name: option, exact: true }).click();
}

for (const matching of ["prefix", "similar"] as const) {
  for (const viewport of [
    { width: 1440, height: 1000 },
    { width: 390, height: 844 },
  ]) {
    test(`compares exact medicine packs and retains the selected versions with ${matching} matching at ${viewport.width}px`, async ({
      page,
    }) => {
      await page.setViewportSize(viewport);
      const { outlet } = await freshOutlet(page);
      const search = await api(
        page,
        "GET",
        `${outlet}/catalogue/drugmaster?q=${encodeURIComponent("TEST Pack comparison")}`,
      );
      const initial = CatalogueSearchResultContract.parse(search);
      expect(initial.matching).toBe("prefix");
      expect(initial.truncated).toBe(false);
      const choices = initial.data;
      expect(choices).toHaveLength(3);
      const selected = choices.find((choice) => choice.pack_size === 100)!;
      expect(selected.manufacturer).toBe("TEST Pack Maker A");
      expect(selected.unit_of_issue).toBe("mL");

      const query = matching === "similar" ? "TEST Pak comparison" : "TEST Pack comparison";
      if (matching === "similar") {
        const prefix = CatalogueSearchResultContract.parse(
          await api(page, "GET", `${outlet}/catalogue/drugmaster?q=${encodeURIComponent(query)}`),
        );
        expect(prefix.data).toEqual([]);
        expect(prefix.matching).toBe("prefix");
      }
      await page.goto("/pharmacy/catalogue");
      await page.getByRole("button", { name: "Add product", exact: true }).click();
      await page
        .getByRole("button", { name: "Search the medicine master instead", exact: true })
        .click();
      await page.getByLabel("Medicine name, composition or barcode", { exact: true }).fill(query);
      if (matching === "similar") await choose(page, "Name matching", "Include similar spellings");
      await choose(page, "Dose form", "solution");
      await page.getByLabel("Strength value", { exact: true }).fill("125.5");
      await choose(page, "Strength unit", "mg");
      await page.getByLabel("Per quantity", { exact: true }).fill("5");
      await choose(page, "Per unit", "mL");
      const searched = page.waitForResponse(
        (response) =>
          response.request().method() === "GET" &&
          new URL(response.url()).pathname.endsWith("/catalogue/drugmaster"),
      );
      await page.getByRole("button", { name: "Search medicines", exact: true }).click();
      const searchResponse = await searched;
      expect(searchResponse.status(), await searchResponse.text()).toBe(200);
      expect(Object.fromEntries(new URL(searchResponse.url()).searchParams)).toEqual({
        q: query,
        ...(matching === "similar" ? { matching } : {}),
        form: "solution",
        strength_value: "125.5",
        strength_unit: "mg",
        per_value: "5",
        per_unit: "mL",
      });
      const responsePage = CatalogueSearchResultContract.parse(await searchResponse.json());
      expect(responsePage.matching).toBe(matching);
      expect(responsePage.truncated).toBe(false);
      const matches = responsePage.data;
      expect(matches.map((pack) => pack.version_id).sort()).toEqual(
        choices
          .filter((pack) => pack.dose_form === "solution")
          .map((pack) => pack.version_id)
          .sort(),
      );
      expect(matches).toHaveLength(2);
      expect((await api(page, "GET", `${outlet}/catalogue/products?limit=20`)).data).toHaveLength(
        0,
      );

      const choice = page.getByRole("button", {
        name: "TEST Pack comparison · TEST Pack comparison solution · 100 mL · TEST Pack Maker A",
        exact: true,
      });
      await expect(choice).toBeVisible();
      await expect(page.getByRole("button", { name: /TEST Pack Maker C/ })).toHaveCount(0);
      await expect(
        page.getByRole("button", {
          name: "TEST Pack comparison · TEST Pack comparison solution · 200 mL · TEST Pack Maker B",
          exact: true,
        }),
      ).toBeVisible();
      await expect(choice).toHaveAccessibleDescription(
        /Form: solution · Route: oral.*TEST Pack comparison alpha: 125\.5 mg per 5 mL.*TEST Pack comparison beta: 0\.25 mg per 5 mL/s,
      );
      const card = choice.locator("xpath=ancestor::li");
      await expect(
        card.getByText("TEST Pack comparison alpha: 125.5 mg per 5 mL", { exact: true }),
      ).toBeVisible();
      await expect(
        card.getByText("TEST Pack comparison beta: 0.25 mg per 5 mL", { exact: true }),
      ).toBeVisible();
      expect(await choice.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(
        true,
      );
      await expect(
        page.getByRole("button", { name: "Add selected medicine", exact: true }),
      ).toHaveCount(0);
      await choice.focus();
      await expect(choice).toBeFocused();
      await choice.press("Enter");
      await expect(choice).toHaveAttribute("aria-pressed", "true");

      const customCode = matching === "similar" ? `TEST.PACK-${viewport.width}` : undefined;
      const localCode = page.getByLabel("Local item code (optional)", { exact: true });
      await expect(localCode).toBeVisible();
      if (customCode) await localCode.fill(` ${customCode.toLowerCase()} `);

      const adoptionRequests: {
        url: string;
        body: string | null;
        tenant: string | null;
        subject: string | null;
      }[] = [];
      let committedReceipt: PharmacyProduct | undefined;
      let committedStatus: number | undefined;
      if (customCode) {
        await page.route("**/catalogue/products/*/from-drugmaster", async (route) => {
          const request = route.request();
          adoptionRequests.push({
            url: request.url(),
            body: request.postData(),
            tenant: await request.headerValue("X-Helivanta-Expected-Tenant"),
            subject: await request.headerValue("X-Helivanta-Expected-Subject"),
          });
          if (adoptionRequests.length === 1) {
            const committed = await route.fetch();
            committedStatus = committed.status();
            committedReceipt = (await committed.json()) as PharmacyProduct;
            await route.abort("failed");
          } else {
            await route.continue();
          }
        });
      }

      const accepted = page.waitForResponse(
        (response) =>
          response.request().method() === "PUT" && response.url().endsWith("/from-drugmaster"),
      );
      await page.getByRole("button", { name: "Add selected medicine", exact: true }).click();
      if (customCode) {
        const retry = page.getByRole("button", { name: "Retry original addition", exact: true });
        await expect(retry).toBeVisible();
        await expect(page.getByRole("alert").filter({ hasText: "unconfirmed" })).toBeVisible();
        await expect(page.getByRole("textbox", { name: "Pack MRP (INR)" })).toBeDisabled();
        await expect(localCode).toBeDisabled();
        await expect(
          page.getByRole("button", { name: "Search medicines", exact: true }),
        ).toBeDisabled();
        expect(committedStatus).toBe(200);
        expect(committedReceipt?.id).toBeTruthy();
        const original = adoptionRequests[0]!;
        const originalId = new URL(original.url).pathname.split("/").at(-2);
        expect(committedReceipt?.id).toBe(originalId);
        expect(original.tenant).toBeTruthy();
        expect(original.subject).toBeTruthy();
        const beforeRetry = (await api(
          page,
          "GET",
          `${outlet}/catalogue/products/${originalId}`,
        )) as PharmacyProduct;
        expect(beforeRetry.sku).toBe(customCode);
        expect(beforeRetry.version).toBe(1);
        expect(beforeRetry.drug_master).toMatchObject({
          product_version_id: selected.version_id,
          formulation_version_id: selected.formulation_version_id,
        });
        await retry.click();
      }
      const response = await accepted;
      expect(response.status(), await response.text()).toBe(200);
      expect(response.request().postDataJSON()).toEqual({
        version_id: selected.version_id,
        formulation_version_id: selected.formulation_version_id,
        currency: "INR",
        mrp_minor: 0,
        ...(customCode ? { sku: customCode } : {}),
      });
      const result = (await response.json()) as PharmacyProduct;
      if (customCode) {
        expect(adoptionRequests).toHaveLength(2);
        expect(adoptionRequests[1]).toEqual(adoptionRequests[0]);
        expect(result).toEqual(committedReceipt);
      }
      await expect(
        page.getByRole("region", { name: "Product TEST Pack comparison", exact: true }),
      ).toBeVisible();
      const retained = await api(page, "GET", `${outlet}/catalogue/products/${result.id}`);
      const expectedCode = customCode ?? `DM-${result.id.toUpperCase()}`;
      expect(result.sku).toBe(expectedCode);
      expect(retained.sku).toBe(expectedCode);
      await expect(
        page
          .getByRole("region", { name: "Product TEST Pack comparison", exact: true })
          .getByText(expectedCode, { exact: true })
          .first(),
      ).toBeVisible();
      expect(retained.drug_master).toEqual(selected);
      expect(retained.pack_size).toBe(100);
      expect(retained.unit_of_issue).toBe("mL");
      expect((await api(page, "GET", `${outlet}/catalogue/products?limit=20`)).data).toHaveLength(
        1,
      );
    });
  }
}
