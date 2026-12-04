try {
  const url = new URL(process.argv[2] || "http://127.0.0.1:3000/ui/v2/login/ready");
  if (url.protocol !== "http:" || !["127.0.0.1", "localhost", "[::1]"].includes(url.hostname))
    throw new Error("readiness must use loopback");
  const response = await fetch(url, {
    signal: AbortSignal.timeout(5000),
    redirect: "error",
  });
  await response.body?.cancel();
  process.exitCode = response.status === 200 ? 0 : 1;
} catch {
  process.exitCode = 1;
}
