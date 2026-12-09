import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";

import { LOGIN_ENDED_HEADER, decideLogin, type LoginQuery } from "@/lib/login-decision";
import { accountOnlyMode } from "@/lib/account-mode";
import { LoginCard } from "./login-card";
import { CognitoLogin } from "./cognito-login";

// /login decides on the server (#915 spec D3, lib/login-decision.ts).
// middleware.ts has already answered every redirect row with a 302, and hands
// the one-shot helivanta_ended value over in a header; this renders the rest.
// The redirect below is only reached if middleware did not run.
export default async function LoginPage({ searchParams }: { searchParams: Promise<LoginQuery> }) {
  if (accountOnlyMode()) {
    const query = await searchParams;
    return <CognitoLogin needsSignIn={query.reason === "signin"} />;
  }
  const [query, jar, requestHeaders] = await Promise.all([searchParams, cookies(), headers()]);
  const decision = decideLogin(query, {
    ended: requestHeaders.get(LOGIN_ENDED_HEADER) ?? undefined,
    session: Boolean(jar.get("helivanta_session")?.value),
  });
  if (decision.kind === "redirect") redirect(decision.location);
  return (
    <LoginCard view={decision.view} ended={"ended" in decision ? decision.ended : undefined} />
  );
}
