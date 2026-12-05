import { execFileSync } from "node:child_process";

export function localMasterKey(root, environment) {
  try {
    const result = execFileSync(
      "make",
      [
        "--no-print-directory",
        "--silent",
        "-f",
        "Makefile",
        "-f",
        "-",
        "__helivanta_local_master_key",
      ],
      {
        cwd: root,
        env: environment,
        encoding: "utf8",
        input:
          ".PHONY: __helivanta_local_master_key\n__helivanta_local_master_key:\n\t@printenv HELIVANTA_DEV_ZITADEL_MASTERKEY\n",
        stdio: ["pipe", "pipe", "pipe"],
        maxBuffer: 4096,
        timeout: 5000,
      },
    );
    const key = result.endsWith("\n") ? result.slice(0, -1) : result;
    if (Buffer.byteLength(key) !== 32) throw new Error("invalid key");
    return key;
  } catch {
    throw new Error("Local identity key configuration is unavailable.");
  }
}
