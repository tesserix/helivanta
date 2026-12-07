export function localRetailEvidenceTimeout(config) {
  // Seven recovery cases each allow seven minutes plus a bounded failure capture.
  return config === "e2e/playwright.local-signup-recovery.config.ts" ? 55 * 60_000 : 960_000;
}
