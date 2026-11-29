import { setTimeout } from "node:timers/promises";

interface RenewalResponse {
  status(): number;
  headers(): Record<string, string>;
  json(): Promise<unknown>;
  dispose(): Promise<void>;
}

interface RenewalRequest {
  post(path: string, options: { timeout: number }): Promise<RenewalResponse>;
}

// The browser also retries unavailable renewal without discarding a valid session.
// Keep rejection, unexpected errors and any cookie on refusal as immediate failures.
export async function renewRecoveredNativeSession(
  request: RenewalRequest,
  wait: (delay: number) => Promise<void> = setTimeout,
): Promise<void> {
  for (let attempt = 0; attempt < 4; attempt++) {
    const response = await request.post("/api/v1/auth/renew", { timeout: 10_000 });
    try {
      const status = response.status();
      if (status === 200) return;
      if (status !== 503) {
        throw new Error(`Unexpected recovered-account renewal status: ${status}`);
      }
      if (Object.keys(response.headers()).some((name) => name.toLowerCase() === "set-cookie")) {
        throw new Error("Unavailable recovered-account renewal issued a cookie");
      }
      const body = await response.json();
      if (
        !body ||
        typeof body !== "object" ||
        !("error" in body) ||
        body.error !== "identity_unavailable"
      ) {
        throw new Error("Recovered-account renewal returned an unexpected failure");
      }
    } finally {
      await response.dispose();
    }
    if (attempt < 3) await wait(250 * 2 ** attempt);
  }
  throw new Error("Recovered-account identity remained unavailable after four renewal attempts");
}
