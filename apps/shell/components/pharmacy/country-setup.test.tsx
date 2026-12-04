import { screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { chooseOption } from "../../test/select";
import { OutletForm } from "./pharmacy-registry-setup";
const pharmacy = {
  id: "0199e000-0000-7000-8000-000000000010",
  code: "TEST",
  name: "TEST Pharmacy",
  ownership_type: "independent" as const,
  onboarding_status: "draft" as const,
  created_at: "2026-10-16T00:00:00Z",
};
afterEach(() => vi.unstubAllGlobals());
it("registers an Indian outlet, the only country offered, with unapproved regulatory status", async () => {
  let submitted: Record<string, unknown> | undefined;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url: string, init?: RequestInit) => {
      if (init?.method === "PUT") {
        submitted = JSON.parse(init.body as string);
        return new Response(
          JSON.stringify({
            id: "0199e000-0000-7000-8000-000000000011",
            ...submitted,
            regulatory_status: "pending_review",
          }),
        );
      }
      return new Response(
        JSON.stringify({ data: [], page: { has_more: false, next_cursor: null } }),
      );
    }),
  );
  const { user } = renderWithProviders(
    // Outlets register in the Outlets & access pane (#1303 E6).
    <OutletForm tenantId="TEST-tenant" pharmacy={pharmacy} />,
  );
  // #1287: India is the only country offered.
  await user.click(screen.getByLabelText("Country"));
  expect((await screen.findAllByRole("option")).map((o) => o.textContent)).toEqual(["India"]);
  await user.keyboard("{Escape}");
  await chooseOption(user, screen.getByLabelText("Country"), "India");
  expect(screen.getByLabelText("IANA time zone")).toHaveValue("Asia/Kolkata");
  expect(screen.getByText(/INR.*regulatory review/i)).toBeInTheDocument();
  await user.type(screen.getByLabelText("Outlet code"), "TEST-IN");
  await user.type(screen.getByLabelText("Outlet name"), "TEST Pune");
  await user.click(screen.getByRole("button", { name: "Register outlet" }));
  await waitFor(() =>
    expect(submitted).toMatchObject({
      country_code: "IN",
      timezone: "Asia/Kolkata",
      code: "TEST-IN",
    }),
  );
  expect(submitted).not.toHaveProperty("licence_approved");
});

it("asks for the missing outlet code and name without posting", async () => {
  const fetcher = vi.fn();
  vi.stubGlobal("fetch", fetcher);
  const { user } = renderWithProviders(<OutletForm tenantId="TEST-tenant" pharmacy={pharmacy} />);
  await user.click(screen.getByRole("button", { name: "Register outlet" }));
  expect(await screen.findByText("Enter the outlet code.")).toBeVisible();
  expect(screen.getByText("Enter the outlet name.")).toBeVisible();
  expect(screen.getByLabelText("Outlet code")).toHaveAttribute("aria-invalid", "true");
  expect(screen.getByLabelText("Outlet name")).toHaveAttribute("aria-invalid", "true");
  expect(fetcher).not.toHaveBeenCalled();
});

it.each([409, 503])(
  "retains a refused outlet and retries its original registration (%s)",
  async (status) => {
    const writes: { url: string; body: unknown }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        writes.push({ url, body: JSON.parse(String(init?.body)) });
        return writes.length === 1 || status === 409
          ? Response.json(
              {
                error: status === 409 ? "conflict" : "internal",
                message: "Registration refused; check and retry.",
              },
              { status },
            )
          : Response.json({ id: url.split("/").at(-1), regulatory_status: "pending_review" });
      }),
    );
    const onSaved = vi.fn();
    const { user } = renderWithProviders(
      <OutletForm tenantId="TEST-tenant" pharmacy={pharmacy} onSaved={onSaved} />,
    );
    await user.type(screen.getByLabelText("Outlet code"), " qa-main ");
    await user.type(screen.getByLabelText("Outlet name"), "SYNTHETIC QA Main Outlet");
    await user.click(screen.getByRole("button", { name: "Register outlet" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Registration refused; check and retry.",
    );
    expect(screen.getByLabelText("Outlet code")).toHaveValue(" qa-main ");
    expect(screen.getByLabelText("Outlet name")).toHaveValue("SYNTHETIC QA Main Outlet");
    expect(onSaved).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Register outlet" }));
    if (status === 409) {
      await waitFor(() => expect(writes).toHaveLength(2));
      expect(onSaved).not.toHaveBeenCalled();
      expect(screen.getByLabelText("Outlet name")).toHaveValue("SYNTHETIC QA Main Outlet");
    } else {
      await waitFor(() => expect(onSaved).toHaveBeenCalledTimes(1));
    }
    expect(writes).toHaveLength(2);
    expect(writes[0]).toEqual(writes[1]);
    expect(writes[0]?.body).toEqual({
      code: "QA-MAIN",
      name: "SYNTHETIC QA Main Outlet",
      country_code: "IN",
      timezone: "Asia/Kolkata",
    });
  },
);
