import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { beginTenantTransition, cancelTenantTransition } from "@helivanta/api";
import { renderWithProviders, releaseSnapshotForTest } from "@helivanta/api/testing";
import { scope, choice, page } from "../../test/receiving-worker";
import { ReceivingWorkShortcut } from "./receiving-work-shortcut";

afterEach(() => {
  act(() => cancelTenantTransition());
  vi.unstubAllGlobals();
  localStorage.clear();
});
function serve(available: boolean, data: unknown[], cursor: string | null = null) {
  const fetch = vi.fn(async (url: string) => {
    if (url === "/api/v1/iam/me/permissions")
      return Response.json({ tenant_id: scope.tenantId, subject: scope.subject, permissions: [] });
    if (url === "/api/v1/workspace/release-capabilities")
      return Response.json(releaseSnapshotForTest(scope, available ? ["unreleased"] : []));
    if (url.startsWith("/api/v1/iam/me/pharmacy-receiving-locations?"))
      return Response.json(page(data, cursor));
    throw new Error("Unexpected TEST receiving shortcut request");
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
it.each([
  { rows: [choice], cursor: null },
  { rows: [], cursor: "TEST-next" },
])("offers the canonical door for current or further candidate work", async ({ rows, cursor }) => {
  serve(true, rows, cursor);
  renderWithProviders(<ReceivingWorkShortcut />);
  expect(await screen.findByRole("link", { name: /My receiving outlets/ })).toHaveAttribute(
    "href",
    "/pharmacy/working-receiving",
  );
  expect(document.body.textContent).not.toContain(choice.employer_name);
  act(() => beginTenantTransition());
  expect(screen.queryByRole("link", { name: /My receiving outlets/ })).not.toBeInTheDocument();
});
it("does not discover or advertise a release-locked receiving page", async () => {
  const fetch = serve(false, [choice]);
  renderWithProviders(<ReceivingWorkShortcut />);
  await waitFor(() =>
    expect(fetch.mock.calls.some(([url]) => url === "/api/v1/workspace/release-capabilities")).toBe(
      true,
    ),
  );
  expect(screen.queryByRole("link", { name: /My receiving outlets/ })).not.toBeInTheDocument();
  expect(fetch.mock.calls.some(([url]) => url.includes("pharmacy-receiving-locations"))).toBe(
    false,
  );
});
it("offers no door when the current account has no receiving duty", async () => {
  const fetch = serve(true, []);
  renderWithProviders(<ReceivingWorkShortcut />);
  await waitFor(() =>
    expect(fetch.mock.calls.some(([url]) => url.includes("pharmacy-receiving-locations"))).toBe(
      true,
    ),
  );
  expect(screen.queryByRole("link", { name: /My receiving outlets/ })).not.toBeInTheDocument();
});
