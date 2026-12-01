import { releasePolicyVersionForTest } from "@helivanta/api/testing";
import { afterEach, expect, it, vi } from "vitest";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { renderWithProviders } from "@helivanta/api/testing";
import { SignupForm } from "./signup-form";

function publicRelease(onboarding = true) {
  const now = Date.now();
  return new Response(
    JSON.stringify({
      policy_version: releasePolicyVersionForTest,
      issued_at: new Date(now).toISOString(),
      expires_at: new Date(now + 60_000).toISOString(),
      onboarding,
    }),
  );
}

function stubSignupApi(
  name: "fetch",
  handler: (path: string, init?: RequestInit) => Promise<Response>,
) {
  vi.stubGlobal(name, (path: string, init?: RequestInit) =>
    path === "/api/v1/auth/release-capabilities"
      ? Promise.resolve(publicRelease())
      : handler(path, init),
  );
}

// The sign-in card's branding provider reads the URL (#1853).
vi.mock("next/navigation", () => ({
  useSearchParams: () => new URLSearchParams(window.location.search),
}));

// The start URL each helper navigates to is pinned in lib/signup-signin.test.ts.
const signinRedirect = vi.hoisted(() => vi.fn());
vi.mock("@/lib/signup-signin", () => ({ signinForCustomerSignup: signinRedirect }));

afterEach(() => {
  vi.unstubAllGlobals();
  signinRedirect.mockReset();
});

async function fillOrganisation(user: ReturnType<typeof userEvent.setup>) {
  await user.type(await screen.findByLabelText("Organisation name"), "TEST Pharmacy");
  await user.click(screen.getByRole("combobox", { name: "Workspace type" }));
  await user.click(screen.getByRole("option", { name: "Independent pharmacy" }));
  await user.click(screen.getByRole("combobox", { name: "State" }));
  await user.click(screen.getByRole("option", { name: "Odisha" }));
}

function notStartedApi(calls: Array<{ path: string; body: unknown }> = []) {
  return vi.fn(async (path: string, init?: RequestInit) => {
    if (init?.method === "POST") calls.push({ path, body: JSON.parse(String(init.body)) });
    return new Response(
      JSON.stringify({ state: init?.method === "POST" ? "provisioning" : "not_started" }),
      { status: 200 },
    );
  });
}

it("submits an independent pharmacy in two steps with no profile and waits for provisioning", async () => {
  const calls: Array<{ path: string; body: unknown }> = [];
  stubSignupApi("fetch", notStartedApi(calls));
  renderWithProviders(<SignupForm />);
  const user = userEvent.setup();
  expect(await screen.findByText("Step 1 of 2")).toBeVisible();
  expect(screen.getByRole("heading", { name: "Your organisation" })).toBeVisible();
  expect(screen.queryByLabelText("Owner email")).not.toBeInTheDocument();
  await fillOrganisation(user);
  await user.click(screen.getByRole("button", { name: "Continue" }));
  expect(await screen.findByRole("heading", { name: "You" })).toHaveFocus();
  expect(screen.getByText("Step 2 of 2")).toBeVisible();
  expect(screen.queryByLabelText("Organisation name")).not.toBeInTheDocument();
  await user.type(screen.getByLabelText("Given name"), "Test");
  await user.type(screen.getByLabelText("Family name"), "Owner");
  await user.type(screen.getByLabelText("Owner email"), "owner@example.test");
  await user.click(screen.getByRole("button", { name: "Create workspace" }));
  await waitFor(() =>
    expect(calls).toEqual([
      {
        path: "/api/v1/auth/signup",
        body: {
          name: "TEST Pharmacy",
          kind: "pharmacy",
          countryCode: "IN",
          stateCode: "OD",
          owner: { givenName: "Test", familyName: "Owner", email: "owner@example.test" },
        },
      },
    ]),
  );
  expect(await screen.findByRole("heading", { name: "Setting up your workspace" })).toHaveFocus();
  expect(screen.queryByText(/is ready$/)).not.toBeInTheDocument();
});

it("keeps every entry when the owner goes back and forward between the steps", async () => {
  stubSignupApi("fetch", notStartedApi());
  renderWithProviders(<SignupForm />);
  const user = userEvent.setup();
  await fillOrganisation(user);
  await user.click(screen.getByRole("button", { name: "Continue" }));
  await user.type(await screen.findByLabelText("Given name"), "Test");
  await user.type(screen.getByLabelText("Owner email"), "owner@example.test");
  await user.click(screen.getByRole("button", { name: "Back" }));
  expect(await screen.findByRole("heading", { name: "Your organisation" })).toHaveFocus();
  expect(screen.getByLabelText("Organisation name")).toHaveValue("TEST Pharmacy");
  expect(screen.getByRole("combobox", { name: "Workspace type" })).toHaveTextContent(
    "Independent pharmacy",
  );
  expect(screen.getByRole("combobox", { name: "State" })).toHaveTextContent("Odisha");
  await user.click(screen.getByRole("button", { name: "Continue" }));
  expect(await screen.findByLabelText("Given name")).toHaveValue("Test");
  expect(screen.getByLabelText("Owner email")).toHaveValue("owner@example.test");
});

it("does not leave the first step without an organisation name", async () => {
  const fetcher = notStartedApi();
  stubSignupApi("fetch", fetcher);
  renderWithProviders(<SignupForm />);
  const user = userEvent.setup();
  await screen.findByLabelText("Organisation name");
  await user.click(screen.getByRole("button", { name: "Continue" }));
  const name = screen.getByLabelText("Organisation name");
  await waitFor(() => expect(name).toHaveAttribute("aria-invalid", "true"));
  expect(document.getElementById("signup-name-error")).toHaveTextContent(
    "Enter your organisation's name.",
  );
  expect(name).toHaveFocus();
  expect(screen.getByRole("heading", { name: "Your organisation" })).toBeVisible();
  expect(fetcher.mock.calls.every((call) => !(call[1] as RequestInit | undefined)?.method)).toBe(
    true,
  );
});

it("requires the owner's names before submitting", async () => {
  const fetcher = notStartedApi();
  stubSignupApi("fetch", fetcher);
  renderWithProviders(<SignupForm />);
  const user = userEvent.setup();
  await fillOrganisation(user);
  await user.click(screen.getByRole("button", { name: "Continue" }));
  await user.type(await screen.findByLabelText("Owner email"), "owner@example.test");
  await user.click(screen.getByRole("button", { name: "Create workspace" }));
  expect(await screen.findByText("Enter your given name.")).toBeVisible();
  expect(screen.getByText("Enter your family name.")).toBeVisible();
  expect(fetcher.mock.calls.every((call) => !(call[1] as RequestInit | undefined)?.method)).toBe(
    true,
  );
});

// #1767 D1/D2: entry chrome (the story panel, or the footer when the layout is
// centred) belongs to the first step only.
it("shows entry chrome on the first step only, with no eyebrow or numbered list", async () => {
  stubSignupApi("fetch", notStartedApi());
  const { container } = renderWithProviders(<SignupForm />);
  const user = userEvent.setup();
  await fillOrganisation(user);
  expect(screen.getByText(/Powered by/)).toBeVisible();
  expect(screen.queryByText(/a workspace of your own/i)).not.toBeInTheDocument();
  // The only list is the signup progress (#1937 D2), not a numbered pitch.
  expect([...container.querySelectorAll("ol")]).toEqual([
    screen.getByRole("list", { name: "Signup progress" }),
  ]);
  expect(screen.queryByText(/^0[1-3]$/)).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Continue" }));
  await screen.findByRole("heading", { name: "You" });
  expect(screen.queryByText(/Powered by/)).not.toBeInTheDocument();
  expect(screen.queryByRole("link", { name: "Sign in to an existing workspace" })).toBeNull();
});

it("does not offer another signup or show readiness when progress is malformed", async () => {
  stubSignupApi(
    "fetch",
    vi.fn(async () => new Response(JSON.stringify({ state: "ready" }), { status: 200 })),
  );
  renderWithProviders(<SignupForm />);
  expect(await screen.findByRole("alert")).toHaveTextContent("Workspace setup is unavailable");
  expect(screen.queryByRole("button", { name: "Create workspace" })).not.toBeInTheDocument();
  expect(screen.queryByRole("heading", { name: /is ready$/ })).not.toBeInTheDocument();
});

it("offers password setup after email proof instead of resending verification", async () => {
  const calls: Array<{ path: string; body: unknown }> = [];
  stubSignupApi(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "POST") calls.push({ path, body: JSON.parse(String(init.body)) });
      return new Response(JSON.stringify({ state: "password_action_required" }), { status: 200 });
    }),
  );
  renderWithProviders(<SignupForm />);
  expect(await screen.findByRole("heading", { name: "Your email is verified" })).toBeVisible();
  await userEvent.setup().click(screen.getByRole("button", { name: "Send password link" }));
  await waitFor(() =>
    expect(calls).toEqual([{ path: "/api/v1/auth/signup/password-link", body: {} }]),
  );
  expect(screen.queryByRole("button", { name: "Resend email" })).not.toBeInTheDocument();
});

// #1762: the email limits are not preamble; they are told when a resend is refused.
it("tells the email limits only when a resend is refused", async () => {
  stubSignupApi(
    "fetch",
    vi.fn(async (_path: string, init?: RequestInit) =>
      init?.method === "POST"
        ? new Response(JSON.stringify({ error: "rate_limited", message: "Too many" }), {
            status: 429,
          })
        : new Response(JSON.stringify({ state: "email_action_required" }), { status: 200 }),
    ),
  );
  renderWithProviders(<SignupForm />);
  expect(await screen.findByRole("heading", { name: "Check your email" })).toBeVisible();
  expect(screen.queryByText(/emails per hour|several emails/)).not.toBeInTheDocument();
  await userEvent.setup().click(screen.getByRole("button", { name: "Resend email" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "You've requested several emails. Try again in about an hour.",
  );
});

// The contract leaves the owner email a bare string; the form checks its shape
// in zod, as type="email" did natively before #1855.
it("refuses a malformed owner email inline without a request", async () => {
  const fetcher = vi
    .fn<(path: string, init?: RequestInit) => Promise<Response>>()
    .mockResolvedValue(new Response(JSON.stringify({ state: "not_started" }), { status: 200 }));
  stubSignupApi("fetch", fetcher);
  renderWithProviders(<SignupForm />);
  const user = userEvent.setup();
  await user.type(await screen.findByLabelText("Organisation name"), "TEST Hospital");
  await user.click(screen.getByRole("button", { name: "Continue" }));
  await user.type(await screen.findByLabelText("Given name"), "Test");
  await user.type(screen.getByLabelText("Family name"), "Owner");
  const email = screen.getByLabelText("Owner email");
  expect(email).toHaveAttribute("type", "text");
  await user.type(email, "not-an-email");
  await user.click(screen.getByRole("button", { name: "Create workspace" }));
  await waitFor(() => expect(email).toHaveAttribute("aria-invalid", "true"));
  expect(email).toHaveAttribute("aria-describedby", "signup-email-error");
  expect(document.getElementById("signup-email-error")).toHaveTextContent(
    "Enter a valid email address.",
  );
  expect(fetcher.mock.calls.every((call) => !(call[1] as RequestInit | undefined)?.method)).toBe(
    true,
  );
});

it("requires a fresh tenant account instead of offering cross-organisation account adoption", async () => {
  stubSignupApi(
    "fetch",
    vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ state: "email_action_required" }), { status: 200 }),
      ),
  );
  renderWithProviders(<SignupForm />);
  expect(await screen.findByRole("heading", { name: "Check your email" })).toHaveFocus();
  expect(
    screen.queryByRole("button", { name: "Continue with an existing account" }),
  ).not.toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Resend email" })).toBeVisible();
  expect(signinRedirect).not.toHaveBeenCalled();
});

it("opens the newly created workspace using its exact tenant", async () => {
  const tenantId = "11111111-1111-4111-8111-111111111111";
  stubSignupApi(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          state: "ready",
          name: "TEST Hospital",
          kind: "hospital",
          tenantId,
          resourceId: "0199e000-0000-7000-8000-000000000010",
        }),
        { status: 200 },
      ),
    ),
  );
  renderWithProviders(<SignupForm />);
  await userEvent.setup().click(await screen.findByRole("button", { name: "Open workspace" }));
  expect(signinRedirect).toHaveBeenCalledWith(tenantId);
});

it("starts a separate blank signup without deleting the existing workspace", async () => {
  let fresh = false;
  const posts: string[] = [];
  stubSignupApi(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "POST") {
        posts.push(path);
        expect(JSON.parse(String(init.body))).toEqual({});
        fresh = true;
      }
      return new Response(
        JSON.stringify(
          fresh
            ? { state: "not_started" }
            : {
                state: "ready",
                name: "Existing hospital",
                kind: "hospital",
                tenantId: "11111111-1111-4111-8111-111111111111",
                resourceId: "0199e000-0000-7000-8000-000000000010",
              },
        ),
        { status: 200 },
      );
    }),
  );
  renderWithProviders(<SignupForm />);
  await userEvent
    .setup()
    .click(await screen.findByRole("button", { name: "Create another workspace" }));
  expect(await screen.findByRole("heading", { name: "Your organisation" })).toBeVisible();
  expect(screen.getByLabelText("Organisation name")).toHaveValue("");
  expect(posts).toEqual(["/api/v1/auth/signup/new"]);
});

it("a disabled signup flag prevents new registration", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) =>
      path === "/api/v1/auth/release-capabilities"
        ? publicRelease(false)
        : new Response(JSON.stringify({ state: "not_started" })),
    ),
  );
  renderWithProviders(<SignupForm />);
  expect(await screen.findByText(/New workspace registration is not available/)).toBeVisible();
  expect(screen.queryByRole("button", { name: "Continue" })).not.toBeInTheDocument();
});

it("unavailable signup decisions do not show a registration form", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) =>
      path === "/api/v1/auth/release-capabilities"
        ? new Response("unavailable", { status: 503 })
        : new Response(JSON.stringify({ state: "not_started" })),
    ),
  );
  renderWithProviders(<SignupForm />);
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Registration availability could not be verified",
  );
  expect(screen.queryByLabelText("Organisation name")).not.toBeInTheDocument();
});

it.each([
  ["email_action_required", "Check your email"],
  ["password_action_required", "Your email is verified"],
])("existing %s journeys continue without requesting a signup decision", async (state, heading) => {
  const fetcher = vi.fn(async () => new Response(JSON.stringify({ state })));
  vi.stubGlobal("fetch", fetcher);
  renderWithProviders(<SignupForm />);
  expect(await screen.findByRole("heading", { name: heading })).toBeVisible();
  expect(fetcher.mock.calls).toHaveLength(1);
});

it("focuses a new signup after a delayed availability decision permits the form", async () => {
  let fresh = false;
  let allow!: (response: Response) => void;
  const decision = new Promise<Response>((resolve) => {
    allow = resolve;
  });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (path.endsWith("/auth/release-capabilities")) return decision;
      if (init?.method === "POST") fresh = true;
      return Response.json(
        fresh
          ? { state: "not_started" }
          : {
              state: "ready",
              name: "Existing hospital",
              kind: "hospital",
              tenantId: "11111111-1111-4111-8111-111111111111",
              resourceId: "0199e000-0000-7000-8000-000000000010",
            },
      );
    }),
  );
  renderWithProviders(<SignupForm />);
  await userEvent
    .setup()
    .click(await screen.findByRole("button", { name: "Create another workspace" }));
  expect(await screen.findByRole("status")).toHaveTextContent("Loading");
  allow(publicRelease());
  await waitFor(() =>
    expect(screen.getByRole("heading", { name: "Your organisation" })).toHaveFocus(),
  );
});

// #1767: since one-email signup the tab that opens the email link signs in.
// This page waits honestly and never starts a second sign-in of its own.
it("waits without promising or starting a sign-in", async () => {
  const tenantId = "11111111-1111-4111-8111-111111111111";
  let ready = false;
  stubSignupApi(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify(
            ready
              ? {
                  state: "ready",
                  name: "QA",
                  kind: "hospital",
                  tenantId,
                  resourceId: "1aee9771-66c3-445c-8b3e-b18f472ca409",
                }
              : { state: "provisioning" },
          ),
          { status: 200 },
        ),
    ),
  );
  renderWithProviders(<SignupForm />);
  expect(await screen.findByText("This can take up to 2 minutes.")).toBeVisible();
  expect(screen.queryByText(/sign you in/)).not.toBeInTheDocument();
  ready = true;
  expect(
    await screen.findByRole("button", { name: "Open workspace" }, { timeout: 6000 }),
  ).toBeVisible();
  expect(signinRedirect).not.toHaveBeenCalled();
});

// Opening the inbox is the next step, so resending is the secondary action.
it("keeps Resend email secondary while waiting for the email", async () => {
  stubSignupApi(
    "fetch",
    vi.fn(
      async () => new Response(JSON.stringify({ state: "email_action_required" }), { status: 200 }),
    ),
  );
  renderWithProviders(<SignupForm />);
  const resend = await screen.findByRole("button", { name: "Resend email" });
  expect(resend.className).toMatch(/\bborder\b/);
  expect(resend.className).not.toMatch(/\bbg-primary\b/);
});

// Coming back later to a ready workspace still offers the button, so the
// page stays usable for "Create another workspace".
it("does not sign in by itself when the workspace was already ready", async () => {
  stubSignupApi(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({
            state: "ready",
            name: "QA",
            kind: "hospital",
            tenantId: "11111111-1111-4111-8111-111111111111",
            resourceId: "1aee9771-66c3-445c-8b3e-b18f472ca409",
          }),
          { status: 200 },
        ),
    ),
  );
  renderWithProviders(<SignupForm />);
  expect(await screen.findByRole("button", { name: "Open workspace" })).toBeVisible();
  await new Promise((r) => setTimeout(r, 300));
  expect(signinRedirect).not.toHaveBeenCalled();
});

// #1937 D2: the indicator sits in the card above the heading and follows the
// screen: Organisation, You, then Verify email once the email is sent.
it("shows signup progress on the form steps and on check your email", async () => {
  stubSignupApi("fetch", notStartedApi());
  const { container } = renderWithProviders(<SignupForm />);
  const user = userEvent.setup();
  await fillOrganisation(user);
  const progress = () => screen.getByRole("list", { name: "Signup progress" });
  const current = () => progress().querySelector('[aria-current="step"]');
  expect(current()).toHaveTextContent("Organisation");
  // Above the page heading, inside the card.
  const heading = screen.getByRole("heading", { name: "Bring your organisation into Helivanta." });
  expect(
    progress().compareDocumentPosition(heading) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(container.querySelector(".login-card")).toContainElement(progress());
  await user.click(screen.getByRole("button", { name: "Continue" }));
  await screen.findByRole("heading", { name: "You" });
  expect(current()).toHaveTextContent("You");
  expect(progress()).toHaveTextContent("Organisation completed");
});

it("marks verify email while the person checks their email", async () => {
  stubSignupApi(
    "fetch",
    vi.fn(
      async () => new Response(JSON.stringify({ state: "email_action_required" }), { status: 200 }),
    ),
  );
  renderWithProviders(<SignupForm />);
  await screen.findByRole("heading", { name: "Check your email" });
  expect(
    screen.getByRole("list", { name: "Signup progress" }).querySelector('[aria-current="step"]'),
  ).toHaveTextContent("Verify email");
});

it("shows no progress when registration is unavailable", async () => {
  vi.stubGlobal("fetch", (path: string) =>
    Promise.resolve(
      path === "/api/v1/auth/release-capabilities"
        ? publicRelease(false)
        : new Response(JSON.stringify({ state: "not_started" }), { status: 200 }),
    ),
  );
  renderWithProviders(<SignupForm />);
  expect(
    await screen.findByText(/New workspace registration is not available/),
  ).toBeInTheDocument();
  expect(screen.queryByRole("list", { name: "Signup progress" })).not.toBeInTheDocument();
});
