import { afterEach, expect, it, vi } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderWithProviders } from "@helivanta/api/testing";
import { BusinessProfilePanel } from "./business-profile";

afterEach(() => vi.unstubAllGlobals());

const tenantId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const resourceId = "0199e000-0000-7000-8000-000000000010";
const address = {
  line1: "10 Test Road",
  line2: "HQ Building",
  city: "Pune",
  district: "Pune",
  postalCode: "411001",
  stateCode: "MH",
  countryCode: "IN",
};
const profile = {
  contact: { phone: "+919876543210", email: "office@example.test" },
  headOffice: address,
  mainBranch: {
    name: "Test Main Branch",
    address: { ...address, line1: "20 Branch Road", line2: "Branch Building" },
  },
};

type Call = { method: string; body?: unknown };
function api(responses: Array<{ status: number; body: unknown }>) {
  const calls: Call[] = [];
  const fetcher = vi.fn(async (_path: string, init?: RequestInit) => {
    calls.push({
      method: init?.method ?? "GET",
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
    });
    const next = responses.length > 1 ? responses.shift()! : responses[0]!;
    return new Response(JSON.stringify(next.body), { status: next.status });
  });
  vi.stubGlobal("fetch", fetcher);
  return { calls, fetcher };
}

function renderPanel(defaultOpen = false) {
  return renderWithProviders(
    <BusinessProfilePanel
      tenantId={tenantId}
      kind="hospital"
      resourceId={resourceId}
      defaultOpen={defaultOpen}
    />,
  );
}

it("reads back persisted business details only when the owner opens the panel", async () => {
  const { fetcher } = api([{ status: 200, body: { profile, version: 1 } }]);
  renderPanel();
  expect(fetcher).not.toHaveBeenCalled();
  await userEvent.setup().click(screen.getByRole("button", { name: "View contact and addresses" }));
  expect(await screen.findByText("office@example.test")).toBeVisible();
  expect(screen.getByText("10 Test Road")).toBeVisible();
  expect(screen.getByText("20 Branch Road")).toBeVisible();
  expect(screen.getByText("Test Main Branch")).toBeVisible();
  expect(screen.getByRole("button", { name: "Edit details" })).toBeVisible();
});

it("asks for missing details and saves them as the first version", async () => {
  const { calls } = api([
    { status: 200, body: { profile: null, version: 0 } },
    {
      status: 200,
      body: { profile: { ...profile, mainBranch: { name: "Main branch", address } }, version: 1 },
    },
  ]);
  renderPanel(true);
  expect(
    await screen.findByText("Add your organisation's contact details and addresses."),
  ).toBeVisible();
  expect(screen.queryByRole("button", { name: "Cancel" })).not.toBeInTheDocument();
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("Organisation phone"), "+919876543210");
  await user.type(screen.getByLabelText("Organisation email"), " office@example.test ");
  await user.type(screen.getByLabelText("Head office address line 1"), address.line1);
  await user.type(screen.getByLabelText("Head office address line 2 (optional)"), address.line2);
  await user.type(screen.getByLabelText("Head office city"), address.city);
  await user.type(screen.getByLabelText("Head office district"), address.district);
  await user.type(screen.getByLabelText("Head office PIN code"), address.postalCode);
  expect(screen.getByLabelText("Main branch name")).toHaveValue("Main branch");
  await user.click(screen.getByRole("button", { name: "Save details" }));
  expect(await screen.findByText("Organisation details saved.")).toBeVisible();
  expect(calls.at(-1)).toEqual({
    method: "PUT",
    body: {
      profile: { ...profile, mainBranch: { name: "Main branch", address } },
      expectedVersion: 0,
    },
  });
  expect(await screen.findByRole("button", { name: "Edit details" })).toBeVisible();
});

it("shows the approved message for each refused field without saving", async () => {
  const { calls } = api([{ status: 200, body: { profile: null, version: 0 } }]);
  renderPanel(true);
  const user = userEvent.setup();
  await user.type(await screen.findByLabelText("Organisation phone"), "98765");
  await user.type(screen.getByLabelText("Head office PIN code"), "4110");
  await user.clear(screen.getByLabelText("Main branch name"));
  await user.click(screen.getByRole("button", { name: "Save details" }));
  for (const message of [
    "Enter the phone number with its country code, for example +919876543210.",
    "Enter a valid email address.",
    "Enter address line 1.",
    "Enter the city.",
    "Enter the district.",
    "Enter a 6-digit PIN code.",
    "Enter the main branch name.",
  ])
    expect(await screen.findByText(message)).toBeVisible();
  expect(screen.getByLabelText("Organisation phone")).toHaveAttribute("aria-invalid", "true");
  expect(calls.every((call) => call.method === "GET")).toBe(true);
});

it("edits prefilled details with their version and discards them on Cancel", async () => {
  const { calls } = api([
    { status: 200, body: { profile, version: 4 } },
    {
      status: 200,
      body: {
        profile: { ...profile, contact: { ...profile.contact, phone: "+919812345678" } },
        version: 5,
      },
    },
  ]);
  renderPanel(true);
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Edit details" }));
  expect(screen.getByLabelText("Organisation phone")).toHaveValue("+919876543210");
  // #1938: the form opens on request, so its first field takes focus.
  expect(screen.getByLabelText("Organisation phone")).toHaveFocus();
  expect(
    screen.getByRole("checkbox", { name: "Main branch uses the head office address" }),
  ).not.toBeChecked();
  expect(screen.getByLabelText("Main branch address line 1")).toHaveValue("20 Branch Road");
  await user.clear(screen.getByLabelText("Organisation phone"));
  await user.type(screen.getByLabelText("Organisation phone"), "+911111111111");
  await user.click(screen.getByRole("button", { name: "Cancel" }));
  expect(screen.getByText("+919876543210")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Edit details" }));
  expect(screen.getByLabelText("Organisation phone")).toHaveValue("+919876543210");
  await user.clear(screen.getByLabelText("Organisation phone"));
  await user.type(screen.getByLabelText("Organisation phone"), "+919812345678");
  await user.click(screen.getByRole("button", { name: "Save details" }));
  await waitFor(() => expect(calls.at(-1)?.method).toBe("PUT"));
  expect(calls.at(-1)?.body).toEqual({
    profile: { ...profile, contact: { ...profile.contact, phone: "+919812345678" } },
    expectedVersion: 4,
  });
  expect(await screen.findByText("+919812345678")).toBeVisible();
});

it("offers the newer details instead of overwriting them after a conflict", async () => {
  const newer = { ...profile, contact: { ...profile.contact, email: "newer@example.test" } };
  const { calls } = api([
    { status: 200, body: { profile, version: 1 } },
    { status: 409, body: { error: "conflict", message: "organisation details changed" } },
    { status: 200, body: { profile: newer, version: 2 } },
  ]);
  renderPanel(true);
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Edit details" }));
  await user.clear(screen.getByLabelText("Organisation email"));
  await user.type(screen.getByLabelText("Organisation email"), "mine@example.test");
  await user.click(screen.getByRole("button", { name: "Save details" }));
  expect(
    await screen.findByText(
      "Someone else changed these details. Reload to see the latest version.",
    ),
  ).toBeVisible();
  expect(screen.queryByText("Organisation details saved.")).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Reload details" }));
  expect(await screen.findByText("newer@example.test")).toBeVisible();
  expect(calls.map((call) => call.method)).toEqual(["GET", "PUT", "GET"]);
});

it("keeps the entries and says so when a save fails", async () => {
  api([
    { status: 200, body: { profile: null, version: 0 } },
    { status: 503, body: { error: "unavailable", message: "unavailable" } },
  ]);
  renderPanel(true);
  const user = userEvent.setup();
  await user.type(await screen.findByLabelText("Organisation phone"), "+919876543210");
  await user.type(screen.getByLabelText("Organisation email"), "office@example.test");
  await user.type(screen.getByLabelText("Head office address line 1"), address.line1);
  await user.type(screen.getByLabelText("Head office city"), address.city);
  await user.type(screen.getByLabelText("Head office district"), address.district);
  await user.type(screen.getByLabelText("Head office PIN code"), address.postalCode);
  await user.click(screen.getByRole("button", { name: "Save details" }));
  expect(await screen.findByText("We could not save the details. Try again.")).toBeVisible();
  expect(screen.getByLabelText("Organisation phone")).toHaveValue("+919876543210");
});

it("does not offer newer details when the account or workspace changed", async () => {
  api([
    { status: 200, body: { profile, version: 1 } },
    { status: 409, body: { error: "session_changed", message: "Your workspace changed." } },
  ]);
  renderPanel(true);
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Edit details" }));
  await user.click(screen.getByRole("button", { name: "Save details" }));
  expect(await screen.findByText("We could not save the details. Try again.")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Reload details" })).not.toBeInTheDocument();
});
