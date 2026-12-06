import { act, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { NavigationGuardProvider, refusedDefault } from "@helivanta/ui";
import { SupplierReferenceConnections } from "./supplier-reference-connections";

const flags = vi.hoisted(() => ({ released: true }));
vi.mock("@helivanta/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@helivanta/api")>()),
  useReleaseCapabilities: () => ({
    available: (key: string) => flags.released && key === "supplier_collaboration",
  }),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));
const id = (n: number) => `0199e000-0000-7000-8000-${String(n).padStart(12, "0")}`;
const scope = {
  tenantId: id(1),
  subject: "TEST-current-configurator",
  product: "supply" as const,
  organizationId: id(2),
  locationId: id(3),
};
const workplace = {
  source_product: "supply",
  source_organization_id: scope.organizationId,
  source_location_id: scope.locationId,
  organization_name: "TEST Named Supplier",
  location_name: "TEST Named Warehouse",
  location_code: "TEST-WH",
  time_zone: "Asia/Kolkata",
  organization_version: 1,
  location_version: 1,
  observed_at: "2026-12-06T01:00:00Z",
};
const connection = {
  id: id(4),
  synthetic: true,
  profile: "helivanta-synthetic-supplier.v1",
  name: "TEST configured supplier",
  version: 2,
  status: "disabled",
  endpoint: "http://127.0.0.1:12345",
  valid_from: "2026-12-01T00:00:00.123456Z",
  expires_at: "2026-12-30T00:00:00Z",
  recorded_at: "2026-12-06T00:00:00Z",
};
const page = (data: unknown[] = [], more = false, cursor: string | null = null) => ({
  data,
  page: { has_more: more, next_cursor: cursor },
});
function mount(current = scope) {
  return renderWithProviders(
    <NavigationGuardProvider>
      <SupplierReferenceConnections scope={current} />
    </NavigationGuardProvider>,
  );
}
function server(read: (path: string, init: RequestInit) => Response | Promise<Response>) {
  const fetch = vi.fn(async (path: string, init: RequestInit = {}) =>
    String(path).endsWith("/supplier-reference-workplace")
      ? Response.json(workplace)
      : read(String(path), init),
  );
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
afterEach(() => {
  vi.unstubAllGlobals();
  flags.released = true;
});
it("shows named source context and a genuine empty configuration list without directory permissions", async () => {
  const fetch = server(() => Response.json(page()));
  mount();
  await screen.findByText("No test supplier connections configured at this workplace.");
  expect(screen.getByText("TEST Named Supplier")).toBeInTheDocument();
  expect(screen.getByText("TEST Named Warehouse")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "New test connection" })).toBeEnabled();
  expect(
    fetch.mock.calls.some(
      ([path]) => String(path).includes("/parties/") || String(path).includes("/pharmacies?"),
    ),
  ).toBe(false);
  expect(screen.queryByText(scope.organizationId)).not.toBeInTheDocument();
  expect(screen.queryByText(scope.subject)).not.toBeInTheDocument();
  for (const [, init] of fetch.mock.calls) {
    const headers = new Headers(init?.headers);
    expect(headers.get("X-Helivanta-Expected-Tenant")).toBe(scope.tenantId);
    expect(headers.get("X-Helivanta-Expected-Subject")).toBe(scope.subject);
  }
});
it("keeps the panel unavailable without making business requests when release is off", () => {
  flags.released = false;
  const fetch = server(() => Response.json(page()));
  mount();
  expect(
    screen.getByText("Test supplier configuration is unavailable for this account."),
  ).toBeInTheDocument();
  expect(fetch).not.toHaveBeenCalled();
});
it("shows private configuration denial without an empty-state or creation bypass", async () => {
  server(() => Response.json({ error: "not_found", message: "TEST denied" }, { status: 404 }));
  mount();
  await screen.findByText(refusedDefault);
  expect(screen.queryByRole("button", { name: "New test connection" })).not.toBeInTheDocument();
  expect(
    screen.queryByText("No test supplier connections configured at this workplace."),
  ).not.toBeInTheDocument();
});
it("loads continuation pages and includes disabled configurations", async () => {
  const fetch = server((path) =>
    Response.json(
      path.includes("cursor=")
        ? page([{ ...connection, id: id(100), name: "TEST next connection" }])
        : page(
            Array.from({ length: 20 }, (_, i) => ({
              ...connection,
              id: id(i + 4),
              name: i === 0 ? connection.name : `TEST connection ${i}`,
              status: i === 0 ? "disabled" : "active",
            })),
            true,
            "TEST-next",
          ),
    ),
  );
  const { user } = mount();
  await screen.findByText(connection.name);
  expect(screen.getByText("Disabled configuration")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Load more connections" }));
  await screen.findByText("TEST next connection");
  expect(fetch.mock.calls.some(([path]) => path.includes("cursor=TEST-next"))).toBe(true);
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Load more connections" })).not.toBeInTheDocument(),
  );
});

it("creates a disabled test configuration with attributed input and preserves the source context", async () => {
  const writes: { path: string; body: Record<string, unknown> }[] = [];
  const fetch = server((path, init) => {
    if (init.method === "PUT") {
      const body = JSON.parse(String(init.body));
      writes.push({ path, body });
      return Response.json(
        {
          ...connection,
          id: path.split("/").at(-1),
          name: body.name,
          endpoint: body.endpoint,
          status: body.status,
          version: 1,
          valid_from: body.valid_from,
          expires_at: body.expires_at,
        },
        { status: 201 },
      );
    }
    return Response.json(page());
  });
  const { user } = mount();
  await screen.findByRole("button", { name: "New test connection" });
  await user.click(screen.getByRole("button", { name: "New test connection" }));
  await user.type(screen.getByLabelText("Test supplier URL"), "http://127.0.0.1:12345");
  await user.type(
    screen.getByLabelText("Reason for this configuration"),
    "TEST reviewed connection setup",
  );
  await user.click(screen.getByRole("button", { name: "Save configuration" }));
  await screen.findByText("Configuration saved.");
  expect(writes).toHaveLength(1);
  expect(writes[0]!.body).toMatchObject({
    synthetic: true,
    expected_version: 0,
    name: "TEST supplier connection",
    endpoint: "http://127.0.0.1:12345",
    status: "disabled",
    reason: "TEST reviewed connection setup",
  });
  expect(writes[0]!.body).not.toHaveProperty("credential_reference");
  expect(writes[0]!.body).not.toHaveProperty("actor_subject");
  expect(writes[0]!.path).toMatch(/supplier-reference-connections\/[0-9a-f-]{36}$/);
  expect(fetch.mock.calls.filter(([, init]) => init?.method === "PUT")).toHaveLength(1);
});

it("edits the selected revision without changing untouched UTC precision", async () => {
  let body: Record<string, unknown> | undefined;
  server((path, init) => {
    if (init.method === "PUT") {
      body = JSON.parse(String(init.body));
      return Response.json({ ...connection, name: body!.name, version: 3 });
    }
    return Response.json(page([connection]));
  });
  const { user } = mount();
  await screen.findByText(connection.name);
  await user.click(screen.getByRole("button", { name: `Edit ${connection.name}` }));
  await user.clear(screen.getByLabelText("Connection name"));
  await user.type(screen.getByLabelText("Connection name"), "TEST revised supplier");
  await user.type(screen.getByLabelText("Reason for this configuration"), "TEST reviewed revision");
  await user.click(screen.getByRole("button", { name: "Save configuration" }));
  await screen.findByText("Configuration saved.");
  expect(body).toMatchObject({
    expected_version: 2,
    valid_from: connection.valid_from,
    expires_at: connection.expires_at,
    name: "TEST revised supplier",
  });
});
it("retains the original save through a lost response and later conflict without reactivating a disabled revision", async () => {
  const original = { ...connection, status: "active" };
  let latest = original;
  const writes: { path: string; body: Record<string, unknown> }[] = [];
  server((path, init) => {
    if (init.method === "PUT") {
      const body = JSON.parse(String(init.body));
      writes.push({ path, body });
      if (writes.length === 1) {
        latest = { ...original, version: 4, status: "disabled" };
        throw new TypeError("TEST lost private response");
      }
      if (writes.length === 2)
        return Response.json(
          { error: "supplier_reference_changed", message: "TEST late conflict" },
          { status: 409 },
        );
      return Response.json({ ...original, version: 3 });
    }
    return Response.json(page([latest]));
  });
  const { user } = mount();
  await screen.findByText(connection.name);
  await user.click(screen.getByRole("button", { name: `Edit ${connection.name}` }));
  await user.type(screen.getByLabelText("Reason for this configuration"), "TEST original intent");
  await user.click(screen.getByRole("button", { name: "Save configuration" }));
  await screen.findByText(
    "The save outcome is unconfirmed. Check the original save before another change.",
  );
  expect(screen.getByLabelText("Reason for this configuration")).toBeDisabled();
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Check original save" })).toBeEnabled(),
  );
  await user.click(screen.getByRole("button", { name: "Check original save" }));
  await waitFor(() => expect(writes).toHaveLength(2));
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Check original save" })).toBeEnabled(),
  );
  await user.click(screen.getByRole("button", { name: "Check original save" }));
  await screen.findByText(
    "Original configuration response recovered. Review the latest listed revision before editing.",
  );
  expect(writes).toHaveLength(3);
  expect(writes[1]).toEqual(writes[0]);
  expect(writes[2]).toEqual(writes[0]);
  expect(screen.getByText("Disabled configuration")).toBeInTheDocument();
  expect(screen.queryByText("Active configuration")).not.toBeInTheDocument();
  expect(screen.queryByText("TEST lost private response")).not.toBeInTheDocument();
});

it("validates required fields inline without sending an invalid configuration", async () => {
  const fetch = server(() => Response.json(page()));
  const { user } = mount();
  await user.click(await screen.findByRole("button", { name: "New test connection" }));
  await user.click(screen.getByRole("button", { name: "Save configuration" }));
  await waitFor(() => expect(screen.getByLabelText("Test supplier URL")).toBeInvalid());
  expect(screen.getByLabelText("Reason for this configuration")).toBeInvalid();
  expect(fetch.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
});

it("preserves a refused stale draft and requires selecting the latest revision", async () => {
  const fetch = server((path, init) =>
    init.method === "PUT"
      ? Response.json({ error: "supplier_reference_changed" }, { status: 409 })
      : Response.json(page([connection])),
  );
  const { user } = mount();
  await user.click(await screen.findByRole("button", { name: `Edit ${connection.name}` }));
  await user.type(screen.getByLabelText("Reason for this configuration"), "TEST stale draft");
  await user.click(screen.getByRole("button", { name: "Save configuration" }));
  await screen.findByText(
    "This configuration changed. Refresh connections and choose its latest revision before editing again.",
  );
  expect(screen.getByLabelText("Reason for this configuration")).toHaveValue("TEST stale draft");
  expect(screen.getByRole("button", { name: "Save configuration" })).toBeDisabled();
  expect(screen.queryByRole("button", { name: "Check original save" })).not.toBeInTheDocument();
  expect(fetch.mock.calls.filter(([, init]) => init?.method === "PUT")).toHaveLength(1);
});

it("withdraws private fields on access loss and retains the original save until access is restored", async () => {
  let denied = false;
  const writes: string[] = [];
  server((path, init) => {
    if (init.method === "PUT") {
      writes.push(String(init.body));
      if (writes.length === 1) {
        denied = true;
        throw new TypeError("TEST lost response with access revoked");
      }
      return Response.json({ ...connection, version: 3 });
    }
    return denied
      ? Response.json({ error: "not_found" }, { status: 404 })
      : Response.json(page([connection]));
  });
  const { user } = mount();
  await user.click(await screen.findByRole("button", { name: `Edit ${connection.name}` }));
  await user.type(screen.getByLabelText("Reason for this configuration"), "TEST retained draft");
  await user.click(screen.getByRole("button", { name: "Save configuration" }));
  await screen.findByText(refusedDefault);
  expect(screen.queryByText(connection.endpoint)).not.toBeInTheDocument();
  expect(screen.queryByLabelText("Reason for this configuration")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Check original save" })).not.toBeInTheDocument();
  denied = false;
  await user.click(screen.getByRole("button", { name: "Check access again" }));
  await user.click(await screen.findByRole("button", { name: "Check original save" }));
  await screen.findByText(
    "Original configuration response recovered. Review the latest listed revision before editing.",
  );
  expect(writes).toHaveLength(2);
  expect(writes[1]).toBe(writes[0]);
});

it("clears the previous outlet draft and ignores a late private read after switching context", async () => {
  let resolveOld: (response: Response) => void = () => {};
  let delayOld = false;
  let waiting = false;
  const fetch = vi.fn(async (path: string) => {
    const next = String(path).includes(`/locations/${id(20)}/`);
    if (String(path).endsWith("/supplier-reference-workplace"))
      return Response.json(
        next
          ? { ...workplace, source_location_id: id(20), location_name: "TEST second warehouse" }
          : workplace,
      );
    if (!next && delayOld)
      return new Promise<Response>((resolve) => {
        resolveOld = resolve;
        waiting = true;
      });
    return Response.json(page(next ? [] : [connection]));
  });
  vi.stubGlobal("fetch", fetch);
  function SwitchingWorkplace() {
    const [current, setCurrent] = useState(scope);
    return (
      <NavigationGuardProvider>
        <button onClick={() => setCurrent({ ...scope, locationId: id(20) })}>
          Switch TEST workplace
        </button>
        <SupplierReferenceConnections scope={current} />
      </NavigationGuardProvider>
    );
  }
  const { user } = renderWithProviders(<SwitchingWorkplace />);
  await user.click(await screen.findByRole("button", { name: `Edit ${connection.name}` }));
  await user.type(screen.getByLabelText("Reason for this configuration"), "TEST private old draft");
  delayOld = true;
  await user.click(screen.getByRole("button", { name: "Refresh connections" }));
  await waitFor(() => expect(waiting).toBe(true));
  await user.click(screen.getByRole("button", { name: "Switch TEST workplace" }));
  await screen.findByText("TEST second warehouse");
  await act(async () => resolveOld(Response.json(page([connection]))));
  expect(screen.queryByLabelText("Reason for this configuration")).not.toBeInTheDocument();
  expect(screen.queryByText(connection.name)).not.toBeInTheDocument();
  expect(screen.queryByText("TEST Named Warehouse")).not.toBeInTheDocument();
  expect(
    screen.getByText("No test supplier connections configured at this workplace."),
  ).toBeInTheDocument();
});

it("reads bounded immutable history and never offers to save a historical revision", async () => {
  const fetch = server((path) => {
    if (path.endsWith("/revisions/2")) return Response.json(connection);
    if (path.endsWith("/revisions/1"))
      return Response.json({
        ...connection,
        version: 1,
        status: "active",
        name: "TEST previous supplier",
      });
    return Response.json(page([connection]));
  });
  const { user } = mount();
  await user.click(
    await screen.findByRole("button", { name: `View history for ${connection.name}` }),
  );
  await screen.findByText("Recorded revision 2");
  expect(screen.getByRole("button", { name: "Later revision" })).toBeDisabled();
  await user.click(screen.getByRole("button", { name: "Earlier revision" }));
  await screen.findByText("Recorded revision 1");
  expect(screen.getByRole("button", { name: "Earlier revision" })).toBeDisabled();
  expect(screen.getByText("TEST previous supplier")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Save configuration" })).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Later revision" }));
  await screen.findByText("Recorded revision 2");
  expect(
    fetch.mock.calls.some(([path]) =>
      path.endsWith(`/supplier-reference-connections/${connection.id}/revisions/1`),
    ),
  ).toBe(true);
  expect(fetch.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
});

it("prevents duplicate rapid submissions while the first command is still in flight", async () => {
  let resolveSave: (response: Response) => void = () => {};
  let saved: Record<string, unknown> = {};
  const fetch = server((path, init) => {
    if (init.method === "PUT") {
      saved = {
        ...connection,
        id: path.split("/").at(-1),
        ...JSON.parse(String(init.body)),
        version: 1,
      };
      delete saved.reason;
      delete saved.expected_version;
      return new Promise<Response>((resolve) => {
        resolveSave = resolve;
      });
    }
    return Response.json(page());
  });
  const { user } = mount();
  await user.click(await screen.findByRole("button", { name: "New test connection" }));
  await user.type(screen.getByLabelText("Test supplier URL"), "http://127.0.0.1:12345");
  await user.type(screen.getByLabelText("Reason for this configuration"), "TEST double click");
  await user.dblClick(screen.getByRole("button", { name: "Save configuration" }));
  expect(screen.getByRole("button", { name: "Save configuration" })).toBeDisabled();
  expect(fetch.mock.calls.filter(([, init]) => init?.method === "PUT")).toHaveLength(1);
  await act(async () => resolveSave(Response.json(saved, { status: 201 })));
  await screen.findByText("Configuration saved.");
});

it("withdraws private history on a current reader refusal without showing an empty state", async () => {
  server((path) =>
    path.includes("/revisions/")
      ? Response.json({ error: "not_found" }, { status: 404 })
      : Response.json(page([connection])),
  );
  const { user } = mount();
  await user.click(
    await screen.findByRole("button", { name: `View history for ${connection.name}` }),
  );
  await screen.findByText(refusedDefault);
  expect(screen.queryByText(connection.name)).not.toBeInTheDocument();
  expect(screen.queryByText(connection.endpoint)).not.toBeInTheDocument();
  expect(
    screen.queryByText("No test supplier connections configured at this workplace."),
  ).not.toBeInTheDocument();
});

it("withdraws an open private draft when its account release capability disappears", async () => {
  const fetch = server(() => Response.json(page([connection])));
  function ChangingRelease() {
    const [, redraw] = useState(0);
    return (
      <NavigationGuardProvider>
        <button
          onClick={() => {
            flags.released = false;
            redraw(1);
          }}
        >
          Withdraw TEST capability
        </button>
        <SupplierReferenceConnections scope={scope} />
      </NavigationGuardProvider>
    );
  }
  const { user } = renderWithProviders(<ChangingRelease />);
  await user.click(await screen.findByRole("button", { name: `Edit ${connection.name}` }));
  await user.type(screen.getByLabelText("Reason for this configuration"), "TEST hidden draft");
  await user.click(screen.getByRole("button", { name: "Withdraw TEST capability" }));
  expect(
    screen.getByText("Test supplier configuration is unavailable for this account."),
  ).toBeInTheDocument();
  expect(screen.queryByLabelText("Reason for this configuration")).not.toBeInTheDocument();
  expect(screen.queryByText(connection.endpoint)).not.toBeInTheDocument();
  expect(fetch.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
});

it("withholds private configurations when owner labels cannot be verified without displaying IDs as names", async () => {
  const fetch = vi.fn(async (path: string) =>
    Response.json(
      String(path).endsWith("/supplier-reference-workplace")
        ? { ...workplace, organization_name: "" }
        : page([connection]),
    ),
  );
  vi.stubGlobal("fetch", fetch);
  mount();
  await screen.findByText("Current workplace or supplier configurations could not be verified.");
  expect(screen.queryByText(scope.organizationId)).not.toBeInTheDocument();
  expect(screen.queryByText(scope.locationId)).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "New test connection" })).not.toBeInTheDocument();
  expect(
    fetch.mock.calls.every(([path]) => String(path).endsWith("/supplier-reference-workplace")),
  ).toBe(true);
});
