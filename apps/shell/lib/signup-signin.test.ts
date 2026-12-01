import { afterEach, expect, it, vi } from "vitest";

import { signinAfterStaffSetup, signinForCustomerSignup } from "./signup-signin";

afterEach(() => {
  window.sessionStorage.clear();
  vi.unstubAllGlobals();
});

function stubNavigation() {
  const assign = vi.fn();
  vi.stubGlobal("location", { ...window.location, assign });
  return assign;
}

// #1778: the staff page marks the tab so /login asks to resume, and the
// unscoped email card resolves the account after the parked password.
it("marks the tab for resume and starts an unscoped sign-in at the API", () => {
  const assign = stubNavigation();
  signinAfterStaffSetup();
  expect(window.sessionStorage.getItem("helivanta.setupResume")).toBe("staff");
  expect(assign).toHaveBeenCalledWith("/api/v1/auth/oidc/start?purpose=email-login");
});

it("continues a signup through the API's start, pinned to its workspace once ready", () => {
  const assign = stubNavigation();
  signinForCustomerSignup();
  signinForCustomerSignup("22222222-2222-4222-8222-222222222222");
  expect(assign.mock.calls).toEqual([
    ["/api/v1/auth/oidc/start?purpose=customer-signup"],
    [
      "/api/v1/auth/oidc/start?purpose=customer-signup-login&tenant=22222222-2222-4222-8222-222222222222",
    ],
  ]);
});
