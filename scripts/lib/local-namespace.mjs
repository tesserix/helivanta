import { execFileSync } from "node:child_process";

// Podman requires consumers to be removed before replacing the app namespace.
// These processes have no durable data; application/identity databases stay put.
export function detachLocalAppContainers(root, env) {
  for (const service of [
    "ingress",
    "global-idle",
    "global-renewal",
    "global-api",
    "api-idle",
    "api-renewal",
    "identity-provisioner",
    "identity-owner",
    "api",
  ]) {
    const ids = execFileSync(
      "docker",
      [
        "ps",
        "-aq",
        "--filter",
        "label=com.docker.compose.project=helivanta-local",
        "--filter",
        `label=com.docker.compose.project.working_dir=${root}`,
        "--filter",
        `label=com.docker.compose.service=${service}`,
      ],
      { env, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] },
    )
      .trim()
      .split(/\s+/)
      .filter(Boolean);
    if (ids.some((id) => !/^[a-f0-9]{12,64}$/.test(id)))
      throw new Error("Invalid local adapter container identity");
    if (ids.length) execFileSync("docker", ["rm", "--force", ...ids], { env, stdio: "ignore" });
  }
}
