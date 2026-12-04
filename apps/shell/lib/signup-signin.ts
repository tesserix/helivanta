import { oidcStartHref } from "./oidc-start";
import { markSetupResume } from "./setup-resume";

// After an invitation sets the password (#1777), sign-in starts at once on the
// single email card: no tenant is known to the page, so the API resolves it.
// The API's start forces a fresh authentication (prompt=login and its
// auth_time check), which max_age=0 asked for in the browser flow.
export function signinAfterStaffSetup(): void {
  markSetupResume("staff");
  window.location.assign(oidcStartHref({ purpose: "email-login" }));
}

export function signinForCustomerSignup(tenantId?: string): void {
  window.location.assign(
    oidcStartHref(
      tenantId ? { purpose: "customer-signup-login", tenantId } : { purpose: "customer-signup" },
    ),
  );
}
