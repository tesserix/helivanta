export async function waitLocalAPI({
  attempts = 60,
  fetcher = fetch,
  delay = () => new Promise((resolve) => setTimeout(resolve, 1000)),
} = {}) {
  for (let attempt = 0; attempt < attempts; attempt++) {
    try {
      const response = await fetcher(
        "http://helivanta.localhost:4301/api/v1/auth/release-capabilities",
        { signal: AbortSignal.timeout(2000), redirect: "error" },
      );
      if (response.ok) return;
    } catch {
      // An app restart may temporarily close its connection.
    }
    if (attempt + 1 < attempts) await delay();
  }
  throw new Error("Local Global API/backend readiness failed");
}
