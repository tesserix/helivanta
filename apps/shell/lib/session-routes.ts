// PUBLIC_PAGES are the pages a person with no session uses. middleware.ts
// admits them without a session and SessionRenewal never renews on them, so
// both read this one list: when they were two copies, /recover-password and
// /roadmap were missing here and a signed-out reset was sent to /login by the
// first renewal, 30 s in (#1944). Plain data, so the Edge middleware and the
// browser can both import it.
export const PUBLIC_PAGES: readonly string[] = [
  "/",
  "/workspace",
  "/roadmap",
  "/signup",
  "/signup/verify",
  "/staff/accept",
  "/recover-password",
  "/ambulance",
];

// isPublicPath also skips /login, which has no session yet by definition.
export function isPublicPath(pathname: string): boolean {
  return PUBLIC_PAGES.includes(pathname) || pathname.startsWith("/login");
}
