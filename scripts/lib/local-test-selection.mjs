const order = ["native", "main", "bulk", "idle", "renewal", "retail-admission"];

export function localTestSelection(env) {
  const files = (env.HELIVANTA_LOCAL_TEST_FILES ?? "")
    .split(",")
    .map((value) => value.trim())
    .filter(Boolean);
  if (files.some((file) => !/^[a-z0-9-]+\.spec\.ts$/.test(file)))
    throw new Error("Select local spec filenames only");
  const phases = env.HELIVANTA_LOCAL_TEST_PHASES
    ? env.HELIVANTA_LOCAL_TEST_PHASES.split(",").map((value) => value.trim())
    : files.length
      ? ["main"]
      : order;
  if (new Set(phases).size !== phases.length || phases.some((phase) => !order.includes(phase)))
    throw new Error("Unknown or repeated local test phase");
  if (files.length && !phases.includes("main"))
    throw new Error("Spec file selection requires the main phase");
  return { phases: order.filter((phase) => phases.includes(phase)), files };
}
