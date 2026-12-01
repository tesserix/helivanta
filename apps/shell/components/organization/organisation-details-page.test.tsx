import { screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { OrganisationDetailsPage } from "./organisation-details-page";

const tenant = "11111111-1111-4111-8111-111111111111";
const id = "0199e000-0000-7000-8000-000000000010";

function serve(permissions: string[], profileStatus = 200) {
  const requested: string[] = [];
  vi.stubGlobal("fetch", async (url: string) => {
    requested.push(url);
    if (url.endsWith("/iam/me/permissions"))
      return Response.json({ tenant_id: tenant, subject: "synthetic-owner", data: permissions });
    if (url.endsWith("/business-profile"))
      return profileStatus === 200
        ? Response.json({ profile: null, version: 0 })
        : Response.json({ error: "not_found" }, { status: profileStatus });
    throw new Error(`Unexpected request: ${url}`);
  });
  return requested;
}

afterEach(() => vi.unstubAllGlobals());

it.each([
  ["hospital", "workforce.hospital.manage", `/workforce/hospitals/${id}/business-profile`],
  ["pharmacy", "pharmacy.access.manage", `/pharmacy/pharmacies/${id}/business-profile`],
] as const)(
  "opens only the addressed %s's details, with the first field focused",
  async (kind, permission, path) => {
    const requested = serve([permission]);
    renderWithProviders(<OrganisationDetailsPage kind={kind} resourceId={id} />);
    const phone = await screen.findByLabelText("Organisation phone");
    await waitFor(() => expect(phone).toHaveFocus());
    expect(screen.getByRole("heading", { name: "Organisation details" })).toBeVisible();
    expect(requested.filter((url) => url.includes("/business-profile"))).toEqual([
      expect.stringMatching(new RegExp(`${path}$`)),
    ]);
    // Nothing else on the page can be taken for this form.
    expect(screen.queryByLabelText("Hospital name")).not.toBeInTheDocument();
  },
);

it.each([
  ["without the permission", ["pharmacy.access.manage"], id],
  ["for an address that is not an id", ["workforce.hospital.manage"], "../../iam"],
])("makes no read %s", async (_case, permissions, resourceId) => {
  const requested = serve(permissions);
  renderWithProviders(<OrganisationDetailsPage kind="hospital" resourceId={resourceId} />);
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Could not load organisation details.",
  );
  expect(requested.some((url) => url.includes("/business-profile"))).toBe(false);
  expect(screen.queryByLabelText("Organisation phone")).not.toBeInTheDocument();
});

it("shows the load failure when the owner refuses the read", async () => {
  serve(["workforce.hospital.manage"], 404);
  renderWithProviders(<OrganisationDetailsPage kind="hospital" resourceId={id} />);
  expect(await screen.findByText("Could not load organisation details.")).toBeVisible();
  expect(screen.queryByLabelText("Organisation phone")).not.toBeInTheDocument();
});
