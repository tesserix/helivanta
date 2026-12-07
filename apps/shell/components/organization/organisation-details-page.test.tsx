import { screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { clearPermissionsCache } from "@helivanta/api";
import { renderWithProviders } from "@helivanta/api/testing";
import { OrganisationDetailsPage } from "./organisation-details-page";

const tenant = "11111111-1111-4111-8111-111111111111";
const id = "0199e000-0000-7000-8000-000000000010";
const roots = {
  hospital: `/workforce/hospitals/${id}`,
  pharmacy: `/pharmacy/pharmacies/${id}`,
} as const;

type Options = {
  permissions: string[];
  level?: "manager" | "reader";
  resourceStatus?: number;
};

function serve({ permissions, level = "manager", resourceStatus = 200 }: Options) {
  const requested: Array<{ url: string; headers: Headers }> = [];
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    requested.push({ url, headers: new Headers(init?.headers) });
    if (url.endsWith("/iam/me/permissions"))
      return Response.json({ tenant_id: tenant, subject: "synthetic-owner", data: permissions });
    if (url.endsWith("/business-profile")) return Response.json({ profile: null, version: 0 });
    if (url.endsWith(roots.hospital) || url.endsWith(roots.pharmacy))
      return resourceStatus === 200
        ? Response.json({ id, name: "QA – Hospital A", access_level: level })
        : Response.json({ error: "not_found" }, { status: resourceStatus });
    throw new Error(`Unexpected request: ${url}`);
  });
  return requested;
}

const reads = (requested: Array<{ url: string }>) =>
  requested.map(({ url }) => url).filter((url) => !url.endsWith("/permissions"));

afterEach(() => {
  vi.unstubAllGlobals();
  // Permissions are cached per browser; a test must not inherit the last one's.
  clearPermissionsCache();
});

it.each([
  ["hospital", "workforce.hospital.manage"],
  ["pharmacy", "pharmacy.access.manage"],
] as const)(
  "names the addressed %s and opens only its details, first field focused",
  async (kind, permission) => {
    const requested = serve({ permissions: [permission] });
    renderWithProviders(<OrganisationDetailsPage kind={kind} resourceId={id} />);
    expect(await screen.findByRole("heading", { name: "QA – Hospital A" })).toBeVisible();
    expect(screen.getByText("Manager access")).toBeVisible();
    const phone = await screen.findByLabelText("Organisation phone");
    await waitFor(() => expect(phone).toHaveFocus());
    expect(screen.getByRole("heading", { name: "Organisation details" })).toBeVisible();
    expect(reads(requested)).toEqual([
      expect.stringMatching(new RegExp(`${roots[kind]}$`)),
      expect.stringMatching(new RegExp(`${roots[kind]}/business-profile$`)),
    ]);
    expect(screen.queryByLabelText("Hospital name")).not.toBeInTheDocument();
  },
);

it("binds the hospital read to the verified account", async () => {
  const requested = serve({ permissions: ["workforce.hospital.manage"] });
  renderWithProviders(<OrganisationDetailsPage kind="hospital" resourceId={id} />);
  await screen.findByRole("heading", { name: "QA – Hospital A" });
  const read = requested.find(({ url }) => url.endsWith(roots.hospital))!;
  expect(read.headers.get("X-Helivanta-Expected-Tenant")).toBe(tenant);
  expect(read.headers.get("X-Helivanta-Expected-Subject")).toBe("synthetic-owner");
});

it("shows a reader the hospital as read-only and never reads its details", async () => {
  const requested = serve({ permissions: ["workforce.hospital.manage"], level: "reader" });
  renderWithProviders(<OrganisationDetailsPage kind="hospital" resourceId={id} />);
  expect(await screen.findByRole("heading", { name: "QA – Hospital A" })).toBeVisible();
  expect(screen.getByText("Read-only access")).toBeVisible();
  expect(screen.queryByText("Could not load organisation details.")).not.toBeInTheDocument();
  expect(screen.queryByLabelText("Organisation phone")).not.toBeInTheDocument();
  expect(requested.some(({ url }) => url.includes("/business-profile"))).toBe(false);
});

it.each([
  ["without the permission", ["pharmacy.access.manage"], id],
  ["for an address that is not an id", ["workforce.hospital.manage"], "../../iam"],
])("makes no read %s", async (_case, permissions, resourceId) => {
  const requested = serve({ permissions });
  renderWithProviders(<OrganisationDetailsPage kind="hospital" resourceId={resourceId} />);
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Could not load organisation details.",
  );
  expect(reads(requested)).toEqual([]);
});

it("shows the shared refusal when the owner does not find the hospital", async () => {
  const requested = serve({ permissions: ["workforce.hospital.manage"], resourceStatus: 404 });
  renderWithProviders(<OrganisationDetailsPage kind="hospital" resourceId={id} />);
  expect(
    await screen.findByText("This wasn't found, or you don't have access to it."),
  ).toBeVisible();
  expect(screen.queryByRole("heading", { name: "QA – Hospital A" })).not.toBeInTheDocument();
  expect(requested.some(({ url }) => url.includes("/business-profile"))).toBe(false);
});
