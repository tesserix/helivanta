import type { Metadata } from "next";
import { PasswordRecoveryRequestContract } from "@helivanta/api";
import { PasswordRecovery } from "@/components/password-recovery";
import { TenantLoginCard } from "@/components/login-branding";

export const metadata: Metadata = {
  title: "Recover your password | Helivanta",
  referrer: "no-referrer",
};

export default async function PasswordRecoveryPage({
  searchParams,
}: {
  searchParams: Promise<{ authRequest?: string | string[] }>;
}) {
  const params = await searchParams;
  const parsed = PasswordRecoveryRequestContract.shape.auth_request_id.safeParse(
    params.authRequest,
  );
  return (
    // The component draws the heading, which names the step (#1947 D1).
    <TenantLoginCard label="Password recovery">
      <PasswordRecovery authRequestId={parsed.success ? parsed.data : undefined} />
    </TenantLoginCard>
  );
}
