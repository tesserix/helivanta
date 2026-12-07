import { useState } from "react";
import { act, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";
import { SetupReadinessPanel } from "./setup-readiness-panel";

const state = vi.hoisted(() => ({
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-owner",
  enabled: true,
  releaseLoading: false,
  transitioning: false,
  releaseError: null as Error | null,
}));
vi.mock("@helivanta/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@helivanta/api")>()),
  usePermissions: () => ({ tenantId: state.tenantId, subject: state.subject }),
  useReleaseCapabilities: () => ({
    isLoading: state.releaseLoading,
    isTransitioning: state.transitioning,
    error: state.releaseError,
    available: () => state.enabled,
    refresh: vi.fn(),
  }),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  subject: "TEST-owner",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
};
const payload = {
  tenant_id: scope.tenantId,
  outlet_id: scope.outletId,
  evaluated_at: "2026-12-05T00:00:00Z",
  business_profile_version: 1,
  checks: [
    { code: "business_setup", status: "ready", reason: "business_profile_recorded" },
    { code: "retail_licence", status: "ready", reason: "retail_licence_in_force" },
    { code: "professional_authority", status: "unknown", reason: "professional_source_unverified" },
  ],
  next_steps: ["obtain_current_professional_authority"],
};
let fetcher: ReturnType<typeof vi.fn>;
beforeEach(() => {
  Object.assign(state, {
    tenantId: scope.tenantId,
    subject: scope.subject,
    enabled: true,
    releaseLoading: false,
    transitioning: false,
    releaseError: null,
  });
  fetcher = vi.fn(async () => Response.json(payload));
  vi.stubGlobal("fetch", fetcher);
});
afterEach(() => vi.unstubAllGlobals());
it("separates recorded setup evidence from unverified professional authority", async () => {
  renderWithProviders(<SetupReadinessPanel scope={scope} />);
  expect(
    await screen.findByText("Professional authority is not verified by this checklist."),
  ).toBeVisible();
  expect(screen.getByText("Reviewed retail licence in force")).toBeVisible();
  expect(screen.getByText(/does not authorize receiving, dispensing or sales/i)).toBeVisible();
});
it.each(["release", "account"])("withholds setup requests for unavailable %s", async (kind) => {
  if (kind === "release") state.enabled = false;
  else state.subject = "TEST-other";
  renderWithProviders(<SetupReadinessPanel scope={scope} />);
  expect(screen.getByRole("status")).toBeVisible();
  expect(fetcher).not.toHaveBeenCalled();
});
it("hides previously ready facts when refresh cannot verify the current source", async () => {
  const { user } = renderWithProviders(<SetupReadinessPanel scope={scope} />);
  await screen.findByText("Reviewed retail licence in force");
  fetcher.mockResolvedValue(
    Response.json({ error: "readiness_unavailable", message: "TEST unavailable" }, { status: 503 }),
  );
  await user.click(screen.getByRole("button", { name: "Refresh setup evidence" }));
  await screen.findByText("Current setup evidence could not be verified.");
  await waitFor(() =>
    expect(screen.queryByText("Reviewed retail licence in force")).not.toBeInTheDocument(),
  );
});

it("withholds previously ready facts while a fresh source check is unresolved", async () => {
  const { user } = renderWithProviders(<SetupReadinessPanel scope={scope} />);
  await screen.findByText("Reviewed retail licence in force");
  let complete!: (response: Response) => void;
  fetcher.mockImplementation(
    () =>
      new Promise<Response>((resolve) => {
        complete = resolve;
      }),
  );
  await user.click(screen.getByRole("button", { name: "Refresh setup evidence" }));
  try {
    expect(screen.getByRole("status")).toHaveTextContent("Refreshing current setup evidence…");
    expect(screen.queryByText("Reviewed retail licence in force")).not.toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Outlet setup evidence" })).toHaveAttribute(
      "aria-busy",
      "true",
    );
    expect(screen.getByRole("button", { name: "Refresh setup evidence" })).toBeDisabled();
  } finally {
    complete(Response.json(payload));
  }
  await screen.findByText("Reviewed retail licence in force");
});

it("returns keyboard focus to the checklist after recovering an unavailable read", async () => {
  fetcher.mockResolvedValue(Response.json({ error: "readiness_unavailable" }, { status: 503 }));
  const { user } = renderWithProviders(<SetupReadinessPanel scope={scope} />);
  const retry = await screen.findByRole("button", { name: "Try again" });
  fetcher.mockResolvedValue(Response.json(payload));
  retry.focus();
  await user.keyboard("{Enter}");
  await screen.findByText("Reviewed retail licence in force");
  await waitFor(() =>
    expect(screen.getByRole("heading", { name: "Outlet setup evidence" })).toHaveFocus(),
  );
});

it("announces the initial read without fabricating setup facts", async () => {
  let complete!: (response: Response) => void;
  fetcher.mockImplementation(
    () =>
      new Promise<Response>((resolve) => {
        complete = resolve;
      }),
  );
  renderWithProviders(<SetupReadinessPanel scope={scope} />);
  expect(screen.getByRole("status")).toHaveTextContent("Loading current setup evidence…");
  expect(screen.queryByText("Reviewed retail licence in force")).not.toBeInTheDocument();
  await waitFor(() => expect(fetcher).toHaveBeenCalledOnce());
  complete(Response.json(payload));
  await screen.findByText("Reviewed retail licence in force");
});

it("explains missing business and licence evidence with only allowed next steps", async () => {
  fetcher.mockResolvedValue(
    Response.json({
      ...payload,
      business_profile_version: 0,
      checks: [
        { code: "business_setup", status: "blocked", reason: "business_profile_missing" },
        { code: "retail_licence", status: "blocked", reason: "retail_licence_missing" },
        payload.checks[2],
      ],
      next_steps: ["contact_setup_manager", "obtain_current_professional_authority"],
    }),
  );
  renderWithProviders(<SetupReadinessPanel scope={scope} />);
  await screen.findByText("Business details still need to be recorded");
  expect(screen.getByText("No reviewed retail licence is in force")).toBeVisible();
  expect(screen.getByText(/Ask an authorized pharmacy setup manager/)).toBeVisible();
  expect(screen.queryByText("Complete the pharmacy's business profile.")).not.toBeInTheDocument();
  expect(screen.getAllByText("(Action needed)")).toHaveLength(2);
  expect(screen.getByText("(Not verified)")).toBeVisible();
});

it.each([401, 403, 404, 409, 503])(
  "withholds current facts on HTTP %s and offers only safe recovery",
  async (status) => {
    fetcher.mockResolvedValue(
      Response.json({ error: status === 409 ? "session_changed" : "unavailable" }, { status }),
    );
    renderWithProviders(<SetupReadinessPanel scope={scope} />);
    await screen.findByRole("alert");
    expect(screen.queryByText("Reviewed retail licence in force")).not.toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Next steps" })).not.toBeInTheDocument();
    if ([401, 403, 404].includes(status)) {
      expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Refresh setup evidence" }),
      ).not.toBeInTheDocument();
    } else {
      expect(screen.getByRole("button", { name: "Try again" })).toBeEnabled();
    }
  },
);

it.each(["loading", "transition", "error"])(
  "does not fetch setup evidence while release availability is %s",
  async (condition) => {
    state.releaseLoading = condition === "loading";
    state.transitioning = condition === "transition";
    state.releaseError = condition === "error" ? new Error("TEST availability unavailable") : null;
    renderWithProviders(<SetupReadinessPanel scope={scope} />);
    expect(screen.getByRole(condition === "error" ? "alert" : "status")).toBeVisible();
    expect(fetcher).not.toHaveBeenCalled();
  },
);

it("removes old-account facts before admitting the next account and ignores its late refresh", async () => {
  let updateScope!: (next: typeof scope) => void;
  function AccountFixture() {
    const [current, setCurrent] = useState(scope);
    updateScope = setCurrent;
    return <SetupReadinessPanel scope={current} />;
  }
  const { user } = renderWithProviders(<AccountFixture />);
  await screen.findByText("Reviewed retail licence in force");
  let complete!: (response: Response) => void;
  fetcher.mockImplementation(
    () =>
      new Promise<Response>((resolve) => {
        complete = resolve;
      }),
  );
  await user.click(screen.getByRole("button", { name: "Refresh setup evidence" }));
  state.subject = "TEST-next-account";
  state.transitioning = true;
  act(() => updateScope({ ...scope }));
  expect(screen.queryByRole("region", { name: "Outlet setup evidence" })).not.toBeInTheDocument();
  expect(screen.getByRole("status")).toHaveTextContent("Checking setup availability…");
  const next = {
    ...payload,
    checks: [
      payload.checks[0],
      { code: "retail_licence", status: "blocked", reason: "retail_licence_missing" },
      payload.checks[2],
    ],
  };
  fetcher.mockResolvedValue(Response.json(next));
  state.transitioning = false;
  act(() => updateScope({ ...scope, subject: state.subject }));
  await screen.findByText("No reviewed retail licence is in force");
  complete(Response.json(payload));
  await waitFor(() =>
    expect(screen.queryByText("Reviewed retail licence in force")).not.toBeInTheDocument(),
  );
  const request = fetcher.mock.calls.at(-1)!;
  expect(new Headers(request[1]?.headers).get("X-Helivanta-Expected-Subject")).toBe(state.subject);
});

it("does not steal focus if a retrying user moves to another task", async () => {
  fetcher.mockResolvedValue(Response.json({ error: "readiness_unavailable" }, { status: 503 }));
  const { user } = renderWithProviders(
    <>
      <button>Another task</button>
      <SetupReadinessPanel scope={scope} />
    </>,
  );
  const retry = await screen.findByRole("button", { name: "Try again" });
  let complete!: (response: Response) => void;
  fetcher.mockImplementation(
    () =>
      new Promise<Response>((resolve) => {
        complete = resolve;
      }),
  );
  await user.click(retry);
  await user.click(screen.getByRole("button", { name: "Another task" }));
  complete(Response.json(payload));
  await screen.findByText("Reviewed retail licence in force");
  expect(screen.getByRole("button", { name: "Another task" })).toHaveFocus();
});

it("restores a refresh control blurred while its current read was busy", async () => {
  const { user } = renderWithProviders(<SetupReadinessPanel scope={scope} />);
  await screen.findByText("Reviewed retail licence in force");
  let complete!: (response: Response) => void;
  fetcher.mockImplementation(
    () =>
      new Promise<Response>((resolve) => {
        complete = resolve;
      }),
  );
  const refresh = screen.getByRole("button", { name: "Refresh setup evidence" });
  await user.click(refresh);
  refresh.blur();
  complete(Response.json(payload));
  await screen.findByText("Reviewed retail licence in force");
  await waitFor(() => expect(refresh).toHaveFocus());
});
