export async function waitLocalSignup({
  attempts = 60,
  fetcher = fetch,
  delay = () => new Promise((resolve) => setTimeout(resolve, 1000)),
} = {}) {
  const origin = "http://helivanta.localhost:4301";
  for (let attempt = 0; attempt < attempts; attempt++) {
    try {
      const request = (cookie) => ({
        headers: { Origin: origin, ...(cookie ? { Cookie: cookie } : {}) },
        signal: AbortSignal.timeout(3000),
        redirect: "error",
      });
      const initial = await fetcher(`${origin}/api/v1/auth/signup`, request());
      const cookie = initial.headers
        .get("set-cookie")
        ?.match(/(?:^|,\s*)(__Host-helivanta-signup=[^;,\s]+)/)?.[1];
      await initial.body?.cancel();
      if (initial.ok && cookie) {
        const owner = await fetcher(`${origin}/api/v1/auth/signup`, request(cookie));
        await owner.body?.cancel();
        if (owner.ok) return;
      }
    } catch {
      // Startup can close the connection before the owner becomes ready.
    }
    if (attempt + 1 < attempts) await delay();
  }
  throw new Error("Local signup owner readiness failed");
}
