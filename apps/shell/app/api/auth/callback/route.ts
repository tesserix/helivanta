import { NextResponse, type NextRequest } from "next/server";

// The browser-run code exchange that lived here is gone (#915 spec D6): the
// PKCE verifier and state it needed were in the tab's sessionStorage, which
// nothing reads any more. Zitadel keeps this redirect URI registered until
// slice 4 (D7), so a sign-in a tab started before the deploy still returns
// here; it cannot be completed, and lands on a fresh start instead of a 404.
// shortcut: deleted with the redirect URI in slice 4.
export function GET(req: NextRequest) {
  return NextResponse.redirect(new URL("/login?again=1", req.url), 302);
}
