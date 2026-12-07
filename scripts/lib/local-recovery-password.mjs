// Recovery acceptance deliberately changes this isolated account's password.
export async function verifyRecoveryFixturePassword({
  enabled,
  environment,
  issuer,
  email,
  subject,
  tenantId,
  pat,
  password,
  verify,
  fetcher = fetch,
}) {
  try {
    await verify();
    return;
  } catch (error) {
    if (
      enabled !== true ||
      environment !== "dev" ||
      issuer !== "http://auth.tesserix.localhost:20080" ||
      email !== "e2e-password-recovery-native-admin@helivanta.dev" ||
      tenantId !== "11111111-1111-1111-1111-111111111111" ||
      !/^[A-Za-z0-9_-]{1,200}$/.test(subject ?? "") ||
      !/HTTP 400/.test(error.message) ||
      !/COMMAND-3M0fs/.test(error.message)
    )
      throw error;
  }
  const url = `${issuer}/v2/users/${subject}`;
  const headers = { Authorization: `Bearer ${pat}`, "Content-Type": "application/json" };
  const response = await fetcher(url, {
    headers,
    redirect: "error",
    signal: AbortSignal.timeout(10000),
  });
  if (!response.ok) throw new Error("local recovery fixture ownership unavailable");
  const { user } = await response.json();
  if (
    user?.userId !== subject ||
    user?.username !== email ||
    user?.human?.email?.email !== email ||
    user?.machine ||
    user?.state !== "USER_STATE_ACTIVE" ||
    user?.details?.resourceOwner !== `helivanta-${tenantId}`
  )
    throw new Error("local recovery fixture ownership mismatch");
  const reset = await fetcher(`${url}/password`, {
    method: "POST",
    headers,
    redirect: "error",
    signal: AbortSignal.timeout(10000),
    body: JSON.stringify({ newPassword: { password, changeRequired: false } }),
  });
  if (!reset.ok) throw new Error("local recovery fixture password restore failed");
  await verify();
}
