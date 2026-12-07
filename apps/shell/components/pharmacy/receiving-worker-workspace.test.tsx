import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { beginTenantTransition, cancelTenantTransition } from "@helivanta/api";
import { renderWithProviders, releaseSnapshotForTest } from "@helivanta/api/testing";
import { ReceivingWorkerWorkspace } from "./receiving-worker-workspace";

import { scope, choice, sibling, page } from "../../test/receiving-worker";
function serve(read: (url: string) => Response | Promise<Response>, available = true) {
  const fetch = vi.fn(async (input: string) => {
    if (input === "/api/v1/iam/me/permissions")
      return Response.json({ tenant_id: scope.tenantId, subject: scope.subject, permissions: [] });
    if (input === "/api/v1/workspace/release-capabilities")
      return Response.json(releaseSnapshotForTest(scope, available ? ["unreleased"] : []));
    if (input.startsWith("/api/v1/iam/me/pharmacy-receiving-locations?")) return read(input);
    throw new Error("Unexpected TEST receiving directory request");
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
afterEach(() => {
  act(() => cancelTenantTransition());
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
});

it("names two current outlets and links each exact receiving scope without stock effects", async () => {
  const fetch = serve(() => Response.json(page([choice, sibling])));
  renderWithProviders(<ReceivingWorkerWorkspace />);
  const first = await screen.findByRole("link", { name: /Receive at TEST Main Outlet/ });
  expect(first).toHaveAttribute(
    "href",
    `/pharmacy/pharmacies/${choice.employer_id}/operating-locations/${choice.location_id}/receiving`,
  );
  expect(screen.getByRole("link", { name: /Receive at TEST Second Outlet/ })).toHaveAttribute(
    "href",
    `/pharmacy/pharmacies/${sibling.employer_id}/operating-locations/${sibling.location_id}/receiving`,
  );
  expect(screen.getAllByText("TEST Independent Pharmacy")).toHaveLength(2);
  expect(document.body.textContent).not.toContain(choice.location_id);
  expect(document.body.textContent).not.toContain(choice.duty_id);
  expect(
    fetch.mock.calls.every(
      ([path]) =>
        path.startsWith("/api/v1/iam/me/") || path === "/api/v1/workspace/release-capabilities",
    ),
  ).toBe(true);
});

it("continues an empty filtered page instead of claiming there is no assigned work", async () => {
  serve((url) => Response.json(url.includes("cursor=") ? page([sibling]) : page([], "TEST-next")));
  const { user } = renderWithProviders(<ReceivingWorkerWorkspace />);
  await user.click(await screen.findByRole("button", { name: "Load more receiving outlets" }));
  await screen.findByRole("link", { name: /Receive at TEST Second Outlet/ });
  expect(screen.queryByText(/No current reviewed receiving duty/)).not.toBeInTheDocument();
});

it("removes names and links during an unavailable refresh and allows a fresh retry", async () => {
  let failed = false;
  serve(() =>
    failed
      ? Response.json({ error: "authorization_unavailable" }, { status: 503 })
      : Response.json(page([choice])),
  );
  const { user } = renderWithProviders(<ReceivingWorkerWorkspace />);
  await screen.findByRole("link", { name: /Receive at TEST Main Outlet/ });
  failed = true;
  await user.click(screen.getByRole("button", { name: "Refresh receiving outlets" }));
  await screen.findByText("Your current receiving outlets could not be verified.");
  expect(screen.queryByRole("link", { name: /Receive at/ })).not.toBeInTheDocument();
  expect(document.body.textContent).not.toContain("TEST Main Outlet");
  failed = false;
  await user.click(screen.getByRole("button", { name: "Try again" }));
  await screen.findByRole("link", { name: /Receive at TEST Main Outlet/ });
});

it("hides current names immediately while changing workspace", async () => {
  const fetch = serve(() => Response.json(page([choice])));
  renderWithProviders(<ReceivingWorkerWorkspace />);
  await screen.findByRole("link", { name: /Receive at TEST Main Outlet/ });
  const count = fetch.mock.calls.length;
  act(() => beginTenantTransition());
  expect(screen.queryByRole("link", { name: /Receive at/ })).not.toBeInTheDocument();
  await screen.findByText("Changing workspace…");
  await waitFor(() => expect(fetch.mock.calls).toHaveLength(count));
});

it("explains an empty directory without suggesting owner or stock permissions", async () => {
  serve(() => Response.json(page([])));
  renderWithProviders(<ReceivingWorkerWorkspace />);
  await screen.findByText(/No current reviewed receiving duty/);
  expect(screen.queryByRole("link", { name: /Receive at/ })).not.toBeInTheDocument();
});

it("keeps the directory unmounted when its canonical page or panel is unavailable", async () => {
  const fetch = serve(() => Response.json(page([choice])), false);
  renderWithProviders(<ReceivingWorkerWorkspace />);
  await screen.findByText("Receiving outlet discovery is not available in this workspace.");
  expect(fetch.mock.calls.some(([url]) => url.includes("pharmacy-receiving-locations"))).toBe(
    false,
  );
  expect(screen.queryByRole("link", { name: /Receive at/ })).not.toBeInTheDocument();
});
