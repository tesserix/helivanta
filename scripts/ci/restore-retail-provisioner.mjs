import { restoreRetailProvisioner } from "../../e2e/local-qa/support/retail-provisioner.ts";
try {
  console.log(
    restoreRetailProvisioner()
      ? "Task-owned provisioner restored"
      : "No retained provisioner pause receipt",
  );
} catch {
  console.error("Task-owned provisioner restoration failed; private capture retained");
  process.exitCode = 1;
}
