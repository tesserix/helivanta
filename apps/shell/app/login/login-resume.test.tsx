import { screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@helivanta/api/testing";

import { LoginCard } from "./login-card";

// The ?authRequest= card, as app/login/page.tsx renders it (#915 spec D3).
const LoginPage = () => <LoginCard view="page" />;
vi.mock("next/navigation", () => ({
  useSearchParams: () => new URLSearchParams(window.location.search),
  useRouter: () => ({ replace: vi.fn() }),
}));

const AUTH_REQUEST_ID = "V2_resume-request";
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

function stub(resume: () => Response | Promise<Response>, request?: () => Promise<Response>) {
  const calls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      calls.push(url);
      if (url.includes("/auth/login/request/") && request) return request();
      if (url.includes("/auth/login/request/"))
        return json(200, {
          id: AUTH_REQUEST_ID,
          client_id: "helivanta-web",
          redirect_uri: "http://localhost:4301/api/v1/auth/oidc/callback",
          scope: ["openid"],
          policies: {
            allow_password: true,
            second_factors: ["totp"],
            ignore_unknown_usernames: false,
          },
        });
      if (url.includes("/auth/login/resume")) return resume();
      if (url.includes("/auth/renew")) return json(401, { error: "unauthenticated" });
      throw new Error(`unexpected fetch ${url}`);
    }),
  );
  return calls;
}

// #1778: after a setup page set the password, /login continues with the
// session the server parked, straight into the authenticator step.
describe("login after password setup", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    window.history.pushState({}, "", `/login?authRequest=${AUTH_REQUEST_ID}`);
  });
  afterEach(() => vi.unstubAllGlobals());

  it("resumes the parked session into enrolment with no password field", async () => {
    window.sessionStorage.setItem("helivanta.setupResume", "signup");
    const calls = stub(() =>
      json(200, {
        enrollment_required: ["totp"],
        totp: {
          uri: "otpauth://totp/Helivanta:new@helivanta.dev?secret=JBSWY3DPEHPK3PXP&issuer=Helivanta",
          secret: "JBSWY3DPEHPK3PXP",
        },
      }),
    );
    renderWithProviders(<LoginPage />);
    expect(
      await screen.findByRole("heading", { name: "Set up two-step verification" }),
    ).toBeVisible();
    expect(screen.queryByLabelText("Password")).not.toBeInTheDocument();
    expect(calls.filter((url) => url.includes("/auth/login/resume"))).toHaveLength(1);
    expect(window.sessionStorage.getItem("helivanta.setupResume")).toBeNull();
  });

  it("shows the ordinary card when nothing was parked", async () => {
    window.sessionStorage.setItem("helivanta.setupResume", "staff");
    stub(() => json(404, { error: "not_found", message: "Nothing to continue." }));
    renderWithProviders(<LoginPage />);
    expect(await screen.findByLabelText("Email or username")).toBeVisible();
    expect(screen.queryByText("Nothing to continue.")).not.toBeInTheDocument();
  });

  it("never asks to resume without the setup marker", async () => {
    const calls = stub(() => json(500, {}));
    renderWithProviders(<LoginPage />);
    expect(await screen.findByLabelText("Email or username")).toBeVisible();
    await waitFor(() =>
      expect(calls.some((url) => url.includes("/auth/login/request/"))).toBe(true),
    );
    expect(calls.some((url) => url.includes("/auth/login/resume"))).toBe(false);
  });
});

const enrolment = () =>
  json(200, {
    enrollment_required: ["totp"],
    totp: {
      uri: "otpauth://totp/Helivanta:new@helivanta.dev?secret=JBSWY3DPEHPK3PXP&issuer=Helivanta",
      secret: "JBSWY3DPEHPK3PXP",
    },
  });
const never = () => new Promise<Response>(() => {});
const progress = () => screen.queryByRole("list", { name: "Signup progress" });

// #1937 D3: from the password to the security setup, every card says
// "Signing you in", inside the card, with signup's progress on Secure account.
describe("one handoff message", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    window.history.pushState({}, "", `/login?authRequest=${AUTH_REQUEST_ID}`);
  });
  afterEach(() => vi.unstubAllGlobals());

  it("says signing you in while the auth request loads after setup", async () => {
    window.sessionStorage.setItem("helivanta.setupResume", "signup");
    stub(never, never);
    const { container } = renderWithProviders(<LoginPage />);
    const heading = await screen.findByRole("heading", { name: "Signing you in" });
    expect(container.querySelector(".login-card")).toContainElement(heading);
    expect(screen.getByRole("status")).toHaveTextContent("Loading");
    expect(screen.queryByText("Sign in to continue.")).not.toBeInTheDocument();
    expect(progress()?.querySelector('[aria-current="step"]')).toHaveTextContent("Secure account");
  });

  it("keeps the plain loading card without a setup note", async () => {
    stub(never, never);
    renderWithProviders(<LoginPage />);
    expect(await screen.findByText("Sign in to continue.")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Signing you in" })).not.toBeInTheDocument();
    expect(progress()).not.toBeInTheDocument();
  });

  it.each([
    ["signup", true],
    ["staff", false],
  ] as const)(
    "shows the resume as the card, not a bare paragraph (%s)",
    async (journey, indicator) => {
      window.sessionStorage.setItem("helivanta.setupResume", journey);
      const calls = stub(never);
      const { container } = renderWithProviders(<LoginPage />);
      await waitFor(() =>
        expect(calls.some((url) => url.includes("/auth/login/resume"))).toBe(true),
      );
      const heading = screen.getByRole("heading", { name: "Signing you in" });
      expect(container.querySelector(".login-card")).toContainElement(heading);
      expect(container.querySelector(".login-card")).toContainElement(screen.getByRole("status"));
      expect(screen.queryByText(/Opening sign-in/)).not.toBeInTheDocument();
      expect(!!progress()).toBe(indicator);
    },
  );
});

// #1937 D4: the first security setup after signup or a staff invitation says
// the account is ready; only signup shows its progress.
describe("first security setup after a setup journey", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    window.history.pushState({}, "", `/login?authRequest=${AUTH_REQUEST_ID}`);
  });
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    ["signup", true],
    ["staff", false],
  ] as const)("opens with your account is ready (%s)", async (journey, indicator) => {
    window.sessionStorage.setItem("helivanta.setupResume", journey);
    stub(enrolment);
    renderWithProviders(<LoginPage />);
    const ready = await screen.findByRole("heading", { level: 2, name: "Your account is ready" });
    expect(
      screen.getByText(
        "Now secure it. Add a passkey or an authenticator app. You'll use it each time you sign in.",
      ),
    ).toBeVisible();
    // Then the existing step, below it.
    const step = screen.getByRole("heading", { level: 2, name: "Set up two-step verification" });
    expect(ready.compareDocumentPosition(step) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(!!progress()).toBe(indicator);
    if (indicator)
      expect(progress()!.querySelector('[aria-current="step"]')).toHaveTextContent(
        "Secure account",
      );
  });
});
