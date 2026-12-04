import { z } from "zod";
import { defineEnv } from "@helivanta/api";

// NEXT_PUBLIC_ vars are inlined at build time, so they must be read
// statically (no dynamic process.env access). The issuer is the only one the
// shell still reads (lib/login-client.ts checks a security-key URL's origin
// against it, at call time); the API starts every sign-in, so the client id
// is no longer read here (#915). app/layout.tsx imports this module, so a
// build without the issuer fails rather than ship a login card that refuses
// every security key.
export const env = defineEnv(
  { NEXT_PUBLIC_ZITADEL_ISSUER_URL: z.string().url() },
  { NEXT_PUBLIC_ZITADEL_ISSUER_URL: process.env.NEXT_PUBLIC_ZITADEL_ISSUER_URL },
);
