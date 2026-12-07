export const bootstrapFailurePrefix = "HELIVANTA_BOOTSTRAP_FAILURE ";
export const bootstrapErrorCodes = [
  "ENOENT",
  "ENOTFOUND",
  "EACCES",
  "EPERM",
  "ECONNREFUSED",
  "EHOSTUNREACH",
  "ETIMEDOUT",
  "EADDRINUSE",
  "UND_ERR_CONNECT_TIMEOUT",
  "UND_ERR_HEADERS_TIMEOUT",
  "UND_ERR_BODY_TIMEOUT",
  "ERR_INVALID_URL",
  "23514",
  "23503",
  "23505",
  "42501",
  "28P01",
  "42P01",
  "42703",
];
const operations = new Set([
  "unknown",
  "initialization",
  "read_machine_pat",
  "find_project",
  "create_project",
  "find_oidc_app",
  "read_oidc_app",
  "create_oidc_app",
  "configure_oidc_app",
  "write_client_configuration",
  "seed_initialization",
  "seed_read_tokens",
  "seed_tenant_identity",
  "seed_secret_retention",
  "seed_identity_machine",
  "seed_manifest",
  "seed_database_connection",
  "seed_user",
  "seed_verify_identity",
  "seed_membership",
  "seed_verify_password",
  "seed_totp",
  "seed_force_mfa",
  "seed_reset_second_factors",
  "seed_workspace",
]);
const errorNames = new Set([
  "unknown",
  "Error",
  "TypeError",
  "RangeError",
  "SyntaxError",
  "AggregateError",
]);
export function bootstrapFailureFacts(operation, error) {
  const facts = {
    operation: operations.has(operation) ? operation : "unknown",
    errorNames: [],
    errorCodes: [],
    httpStatuses: [],
  };
  const queue = [error],
    seen = new Set();
  for (let i = 0; i < queue.length && i < 8; i++) {
    const entry = queue[i];
    if (!entry || typeof entry !== "object" || seen.has(entry)) continue;
    seen.add(entry);
    facts.errorNames.push(errorNames.has(entry.name) ? entry.name : "unknown");
    if (bootstrapErrorCodes.includes(entry.code)) facts.errorCodes.push(entry.code);
    if (Number.isInteger(entry.status) && entry.status >= 400 && entry.status <= 599)
      facts.httpStatuses.push(entry.status);
    queue.push(entry.cause);
    if (Array.isArray(entry.errors)) queue.push(...entry.errors.slice(0, 8));
  }
  for (const key of ["errorNames", "errorCodes", "httpStatuses"])
    facts[key] = [...new Set(facts[key])].sort();
  return facts;
}
export function parseBootstrapFailure(log) {
  if (typeof log !== "string") return null;
  const line = log
    .split(/\r?\n/)
    .filter((line) => line.startsWith(bootstrapFailurePrefix))
    .at(-1);
  if (!line || line.length > 4096) return null;
  try {
    const facts = JSON.parse(line.slice(bootstrapFailurePrefix.length));
    if (
      !facts ||
      typeof facts !== "object" ||
      Object.keys(facts).length !== 4 ||
      !operations.has(facts.operation)
    )
      return null;
    for (const [key, valid] of [
      ["errorNames", (value) => errorNames.has(value)],
      ["errorCodes", (value) => bootstrapErrorCodes.includes(value)],
      ["httpStatuses", (value) => Number.isInteger(value) && value >= 400 && value <= 599],
    ])
      if (!Array.isArray(facts[key]) || facts[key].length > 8 || !facts[key].every(valid))
        return null;
    return {
      operation: facts.operation,
      errorNames: facts.errorNames,
      errorCodes: facts.errorCodes,
      httpStatuses: facts.httpStatuses,
    };
  } catch {
    return null;
  }
}
