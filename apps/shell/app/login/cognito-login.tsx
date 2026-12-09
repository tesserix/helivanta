import { Button } from "@/components/account/button";

export function CognitoLogin({ needsSignIn }: { needsSignIn: boolean }) {
  return (
    <main
      className="grid min-h-svh place-items-center bg-background px-6 py-12 text-foreground"
      data-auth-surface="cognito-account"
    >
      <section
        className="w-full max-w-md rounded-lg border border-border bg-card p-8 shadow-sm"
        aria-labelledby="signin-heading"
      >
        <p className="mb-8 text-sm font-semibold tracking-wide">
          Helivanta{" "}
          <span className="ml-2 rounded-sm bg-muted px-2 py-1 text-xs font-normal text-muted-foreground">
            Dev
          </span>
        </p>
        <h1 id="signin-heading" className="text-2xl font-semibold tracking-tight">
          Sign in to your account
        </h1>
        <p className="mt-3 text-sm leading-6 text-muted-foreground">
          Continue with your Google account or email.
        </p>
        {needsSignIn && (
          <p className="mt-4 rounded-lg bg-muted p-3 text-sm" role="status">
            Please sign in again to continue.
          </p>
        )}
        <Button asChild className="mt-8 w-full">
          <a href="/api/v1/auth/oidc/start">Continue with Google</a>
        </Button>
        <Button asChild variant="outline" className="mt-3 w-full">
          <a href="/api/v1/auth/oidc/start?method=email">Continue with email</a>
        </Button>
        <p className="mt-8 text-xs leading-5 text-muted-foreground">
          Hospital workspaces are not available in this development environment yet.
        </p>
      </section>
    </main>
  );
}
