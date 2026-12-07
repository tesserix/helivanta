import { act, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import {
  beginTenantTransition,
  cancelTenantTransition,
  capabilityForPage,
  usePermissions,
  useReleaseCapabilities,
} from "@helivanta/api";
import {
  renderWithProviders,
  releaseSnapshotForTest,
  releaseDefinitionsForTest,
} from "@helivanta/api/testing";
import { ZONES } from "@helivanta/ui";
import Dashboard from "./page";

const scope = {
  tenantId: "11111111-1111-4111-8111-111111111111",
  subject: "synthetic-release-owner",
};
const mvp = [
  "onboarding",
  "team_accounts",
  "staff_core",
  "department_teams",
  "pharmacy_setup",
  "pharmacy_staff",
];
const mvpCards = [
  "/docs",
  "/pharmacy/stocktake-recovery",
  "/pharmacy/staff",
  "/pharmacy/setup",
  "/workforce",
  "/workforce/pharmacy-staff",
  "/workforce/department-teams",
  "/workforce/postings",
  "/workforce/posting-reviews",
  "/workforce/pharmacy-relationships",
  "/workforce/employment-reviews",
  "/workforce/person-reviews",
  "/workforce/access",
  "/workforce/setup",
  "/workforce/credentials",
  "/settings/security",
  "/settings/organization",
  "/settings/branding",
].sort();
const permissions = [
  ...new Set(
    ZONES.flatMap((zone) => [
      zone.permission,
      ...zone.pages.flatMap((page) => [page.permission, ...(page.alternativePermissions ?? [])]),
    ]),
  ),
];

function effectiveWithout(key: string) {
  const enabled = new Set(mvp.filter((item) => item !== key));
  for (const definition of releaseDefinitionsForTest)
    if (definition.dependencies.some((dependency) => !enabled.has(dependency)))
      enabled.delete(definition.key);
  return [...enabled];
}

const incompleteHospital = {
  id: "0199e000-0000-7000-8000-000000000010",
  name: "TEST Hospital",
  access_level: "manager",
  business_profile_complete: false,
};

function mockOwner(
  read: () => Response,
  hospitals: unknown[] = [],
  kind: string | (() => Response) = "hospital",
) {
  // The prompt needs the hospital manager permission no page declares.
  const granted = hospitals.length ? [...permissions, "workforce.hospital.manage"] : permissions;
  vi.stubGlobal("fetch", async (url: string) => {
    if (url.endsWith("/workforce/workspace-context"))
      return typeof kind === "function"
        ? kind()
        : Response.json({ tenant_id: scope.tenantId, subject: scope.subject, kind });
    if (url.includes("/workforce/hospitals?") || url.includes("/pharmacy/pharmacies?"))
      return Response.json({
        data: url.includes("/workforce/hospitals?") ? hospitals : [],
        page: { next_cursor: null, has_more: false },
      });
    if (url.endsWith("/iam/me/permissions"))
      return Response.json({
        tenant_id: scope.tenantId,
        subject: scope.subject,
        data: granted,
      });
    if (url.endsWith("/workspace/release-capabilities")) return read();
    if (url.includes("/iam/me/pharmacy-stocktake-locations?"))
      return Response.json({ data: [], page: { next_cursor: null, has_more: false } });
    throw new Error(`Unexpected dashboard business request: ${url}`);
  });
}

function cardPaths() {
  const navigation =
    screen.queryByRole("navigation", { name: "Department shortcuts" }) ??
    screen.getByRole("navigation", { name: "Account shortcuts" });
  return within(navigation)
    .getAllByRole("link")
    .map((link) => link.getAttribute("href"))
    .sort();
}

function RefreshCapabilities() {
  const release = useReleaseCapabilities();
  const identity = usePermissions();
  return (
    <>
      <button onClick={() => void release.refresh()}>Refresh test availability</button>
      <p role="status">
        {!identity.subject || identity.isLoading || release.isLoading
          ? "Test availability pending"
          : release.error
            ? "Test availability refused"
            : "Test availability settled"}
      </p>
    </>
  );
}

function mountReleaseDashboard() {
  return renderWithProviders(
    <>
      <Dashboard />
      <RefreshCapabilities />
    </>,
  );
}

afterEach(() => {
  act(() => cancelTenantTransition());
  vi.unstubAllGlobals();
  window.localStorage.clear();
});

it("keeps an independent pharmacy owner's dashboard free of hospital-only shortcuts", async () => {
  mockOwner(() => Response.json(releaseSnapshotForTest(scope, mvp)), [], "pharmacy");
  mountReleaseDashboard();
  await screen.findByText("Test availability settled");
  await waitFor(() =>
    expect(cardPaths()).toEqual(
      [
        "/docs",
        "/pharmacy/setup",
        "/pharmacy/staff",
        "/pharmacy/stocktake-recovery",
        "/settings/branding",
        "/settings/security",
        "/workforce/access",
        "/workforce/pharmacy-staff",
      ].sort(),
    ),
  );
});

it("withholds product shortcuts until unavailable onboarding context recovers", async () => {
  let refused = true;
  mockOwner(
    () => Response.json(releaseSnapshotForTest(scope, mvp)),
    [],
    () =>
      refused
        ? Response.json({ error: "workspace_context_unavailable" }, { status: 503 })
        : Response.json({ tenant_id: scope.tenantId, subject: scope.subject, kind: "hospital" }),
  );
  mountReleaseDashboard();
  expect(await screen.findByRole("status", { name: "Workspace verification" })).toBeVisible();
  await waitFor(() =>
    expect(cardPaths()).toEqual(["/docs", "/settings/branding", "/settings/security"]),
  );
  refused = false;
  await waitFor(() => expect(cardPaths()).toEqual(mvpCards), { timeout: 5_000 });
});

it("shows only enabled MVP cards when recovery is eligible and the owner has every permission", async () => {
  expect(
    releaseDefinitionsForTest.find((item) => item.key === "staff_mfa_recovery")?.eligible,
  ).toBe(true);
  mockOwner(() => Response.json(releaseSnapshotForTest(scope, mvp)));
  mountReleaseDashboard();
  await screen.findByText("Test availability settled");
  await waitFor(() => expect(cardPaths()).toEqual(mvpCards));
  expect(screen.queryByText("Hospital overview")).not.toBeInTheDocument();
  expect(screen.getByRole("link", { name: /Documentation/ })).toHaveAttribute("href", "/docs");
  expect(
    screen.getByText("Check saved stocktake outcomes and cancel unfinished counts"),
  ).toBeVisible();
  expect(
    screen.queryByText("Stock on hand, receiving, expiry and the product catalogue"),
  ).not.toBeInTheDocument();
});

it.each(mvp)("removes every unavailable destination when %s is disabled", async (disabled) => {
  const enabled = effectiveWithout(disabled);
  mockOwner(() => Response.json(releaseSnapshotForTest(scope, enabled)));
  mountReleaseDashboard();
  await screen.findByText("Test availability settled");
  const expected = mvpCards.filter((path) => {
    const key = capabilityForPage(path);
    return key === "baseline" || enabled.includes(key ?? "");
  });
  await waitFor(() => expect(cardPaths()).toEqual(expected));
});

it("updates existing cards when a refreshed effective flag changes", async () => {
  let enabled = mvp;
  mockOwner(() => Response.json(releaseSnapshotForTest(scope, enabled)));
  const { user } = mountReleaseDashboard();
  await waitFor(() => expect(cardPaths()).toEqual(mvpCards));
  enabled = effectiveWithout("team_accounts");
  await user.click(screen.getByRole("button", { name: "Refresh test availability" }));
  await waitFor(() => expect(cardPaths()).toEqual(["/docs", "/settings/security"]));
  enabled = mvp;
  await user.click(screen.getByRole("button", { name: "Refresh test availability" }));
  await waitFor(() => expect(cardPaths()).toEqual(mvpCards));
});

it.each(["unavailable", "wrong account"])(
  "withholds business cards for %s release state",
  async (state) => {
    mockOwner(() =>
      state === "unavailable"
        ? Response.json({ error: "unavailable" }, { status: 503 })
        : Response.json(releaseSnapshotForTest({ ...scope, subject: "another-account" }, mvp)),
    );
    mountReleaseDashboard();
    await screen.findByText("Test availability refused");
    await waitFor(() => expect(cardPaths()).toEqual(["/docs", "/settings/security"]));
  },
);

it("immediately removes the previous tenant's cards during account switching", async () => {
  mockOwner(() => Response.json(releaseSnapshotForTest(scope, mvp)));
  mountReleaseDashboard();
  await waitFor(() => expect(cardPaths()).toEqual(mvpCards));
  act(() => beginTenantTransition());
  expect(cardPaths()).toEqual(["/docs", "/settings/security"]);
});

// #1767: the organisation-details prompt follows its destination page's flag,
// like every dashboard card.
it.each([
  [mvp, true],
  [effectiveWithout("staff_core"), false],
])(
  "prompts for missing organisation details only while Staff is released",
  async (enabled, shown) => {
    mockOwner(() => Response.json(releaseSnapshotForTest(scope, enabled)), [incompleteHospital]);
    mountReleaseDashboard();
    await screen.findByText("Test availability settled");
    await waitFor(() => expect(cardPaths().length).toBeGreaterThan(0));
    if (shown)
      expect(
        await screen.findByRole("link", { name: /Add organisation details for TEST Hospital/ }),
      ).toHaveAttribute("href", `/workforce/hospitals/${incompleteHospital.id}/details`);
    else {
      await new Promise((resolve) => setTimeout(resolve, 50));
      expect(
        screen.queryByRole("navigation", { name: "Finish setting up" }),
      ).not.toBeInTheDocument();
    }
  },
);
