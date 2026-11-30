import { act, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { beginTenantTransition, cancelTenantTransition } from "@helivanta/api";
import { renderWithProviders, releaseSnapshotForTest } from "@helivanta/api/testing";
import { BusinessProfilePrompt } from "./business-profile-prompt";

const scope = { tenantId: "11111111-1111-4111-8111-111111111111", subject: "synthetic-owner" };
const hospitalId = "0199e000-0000-7000-8000-000000000010";
const otherHospital = "0199e000-0000-7000-8000-000000000011";
const pharmacyId = "0199e000-0000-7000-8000-000000000020";
const page = (data: unknown[]) => ({ data, page: { has_more: false, next_cursor: null } });
const all = ["workforce.hospital.manage", "pharmacy.access.manage", "pharmacy.catalogue.read"];
const flags = ["onboarding", "team_accounts", "staff_core", "pharmacy_setup"];

type Options = {
  permissions?: string[];
  enabled?: string[];
  hospitals?: unknown[] | "error";
  pharmacies?: unknown[] | "error";
};

function serve({
  permissions = all,
  enabled = flags,
  hospitals = [
    {
      id: hospitalId,
      name: "TEST Hospital",
      access_level: "manager",
      business_profile_complete: false,
    },
  ],
  pharmacies = [],
}: Options = {}) {
  const requested: string[] = [];
  vi.stubGlobal("fetch", async (url: string) => {
    requested.push(url);
    if (url.endsWith("/iam/me/permissions"))
      return Response.json({
        tenant_id: scope.tenantId,
        subject: scope.subject,
        data: permissions,
      });
    if (url.endsWith("/workspace/release-capabilities"))
      return Response.json(releaseSnapshotForTest(scope, enabled));
    if (url.endsWith("/workforce/hospitals?business_profile=missing&limit=6"))
      return hospitals === "error"
        ? Response.json({ error: "unavailable" }, { status: 503 })
        : Response.json({
            ...page(hospitals.slice(0, 6)),
            page: {
              has_more: hospitals.length > 6,
              next_cursor: hospitals.length > 6 ? "next" : null,
            },
          });
    if (url.endsWith("/pharmacy/pharmacies?business_profile=missing&limit=6"))
      return pharmacies === "error"
        ? Response.json({ error: "unavailable" }, { status: 503 })
        : Response.json(page(pharmacies));
    throw new Error(`Unexpected request: ${url}`);
  });
  return requested;
}

afterEach(() => {
  act(() => cancelTenantTransition());
  vi.unstubAllGlobals();
  window.localStorage.clear();
});

async function settled(requested: string[], path: string) {
  await waitFor(() => expect(requested.some((url) => url.endsWith(path))).toBe(true));
  await new Promise((resolve) => setTimeout(resolve, 50));
}

it("prompts a hospital manager for the details of each hospital without them", async () => {
  serve({
    hospitals: [
      {
        id: hospitalId,
        name: "TEST Hospital",
        access_level: "manager",
        business_profile_complete: false,
      },
      {
        id: otherHospital,
        name: "TEST Complete",
        access_level: "manager",
        business_profile_complete: true,
      },
    ],
    pharmacies: [{ id: pharmacyId, name: "TEST Pharmacy", business_profile_complete: false }],
  });
  renderWithProviders(<BusinessProfilePrompt />);
  const region = await screen.findByRole("navigation", { name: "Finish setting up" });
  const hospital = await within(region).findByRole("link", {
    name: /Add organisation details for TEST Hospital/,
  });
  expect(hospital).toHaveAttribute("href", `/workforce?hospital=${hospitalId}&details=edit`);
  expect(hospital).toHaveTextContent(
    "Add a contact phone, organisation email and the head office and main branch addresses.",
  );
  expect(
    await within(region).findByRole("link", { name: /Add organisation details for TEST Pharmacy/ }),
  ).toHaveAttribute("href", `/pharmacy/setup?pharmacy=${pharmacyId}&details=edit`);
  expect(within(region).queryByText(/TEST Complete/)).not.toBeInTheDocument();
});

it("never prompts someone who cannot edit the hospital", async () => {
  const requested = serve({ permissions: [] });
  renderWithProviders(<BusinessProfilePrompt />);
  await settled(requested, "/workspace/release-capabilities");
  expect(screen.queryByRole("navigation", { name: "Finish setting up" })).not.toBeInTheDocument();
});

it("never prompts for a hospital the viewer only reads", async () => {
  const requested = serve({
    hospitals: [
      {
        id: hospitalId,
        name: "TEST Hospital",
        access_level: "reader",
        business_profile_complete: false,
      },
    ],
  });
  renderWithProviders(<BusinessProfilePrompt />);
  await settled(requested, "/workforce/hospitals?business_profile=missing&limit=6");
  expect(screen.queryByRole("navigation", { name: "Finish setting up" })).not.toBeInTheDocument();
});

it("stops prompting once details exist, and when completeness is not reported", async () => {
  const requested = serve({
    hospitals: [
      {
        id: hospitalId,
        name: "TEST Hospital",
        access_level: "manager",
        business_profile_complete: true,
      },
      { id: otherHospital, name: "TEST Older API", access_level: "manager" },
    ],
  });
  renderWithProviders(<BusinessProfilePrompt />);
  await settled(requested, "/workforce/hospitals?business_profile=missing&limit=6");
  expect(screen.queryByRole("navigation", { name: "Finish setting up" })).not.toBeInTheDocument();
});

it("shows nothing when the list fails or the destination is not released", async () => {
  const failed = serve({ hospitals: "error" });
  const { unmount } = renderWithProviders(<BusinessProfilePrompt />);
  await settled(failed, "/workforce/hospitals?business_profile=missing&limit=6");
  expect(screen.queryByRole("navigation", { name: "Finish setting up" })).not.toBeInTheDocument();
  unmount();
  vi.unstubAllGlobals();
  const unreleased = serve({ enabled: ["onboarding", "team_accounts"] });
  renderWithProviders(<BusinessProfilePrompt />);
  await settled(unreleased, "/workspace/release-capabilities");
  expect(screen.queryByRole("navigation", { name: "Finish setting up" })).not.toBeInTheDocument();
  expect(unreleased.some((url) => url.includes("/workforce/hospitals"))).toBe(false);
});

it("withdraws the prompt during an account switch", async () => {
  serve();
  renderWithProviders(<BusinessProfilePrompt />);
  await screen.findByRole("navigation", { name: "Finish setting up" });
  act(() => beginTenantTransition());
  expect(screen.queryByRole("navigation", { name: "Finish setting up" })).not.toBeInTheDocument();
});

it("shows five prompts and one line linking to the rest when more need details", async () => {
  serve({
    hospitals: Array.from({ length: 7 }, (_, i) => ({
      id: `0199e000-0000-7000-8000-00000000010${i}`,
      name: `TEST Hospital ${i}`,
      access_level: "manager",
      business_profile_complete: false,
    })),
  });
  renderWithProviders(<BusinessProfilePrompt />);
  const region = await screen.findByRole("navigation", { name: "Finish setting up" });
  await waitFor(() =>
    expect(
      within(region).getAllByRole("link", { name: /Add organisation details for/ }),
    ).toHaveLength(5),
  );
  expect(
    within(region).getByText("More hospitals and pharmacies need organisation details."),
  ).toBeVisible();
  expect(within(region).getByRole("link", { name: "See all" })).toHaveAttribute(
    "href",
    "/workforce?business_profile=missing",
  );
});

it("shows no overflow line when every prompt fits", async () => {
  serve();
  renderWithProviders(<BusinessProfilePrompt />);
  const region = await screen.findByRole("navigation", { name: "Finish setting up" });
  await within(region).findByRole("link", { name: /Add organisation details for TEST Hospital/ });
  expect(within(region).queryByRole("link", { name: "See all" })).not.toBeInTheDocument();
});
