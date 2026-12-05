import { execFileSync } from "node:child_process";
import { realpathSync } from "node:fs";
import path from "node:path";

export function restartRetailApi() {
  if (!process.env.DOCKER_HOST?.startsWith("unix://"))
    throw new Error("Licence recovery requires the explicitly selected local Unix daemon");
  const docker = (args: string[]) =>
    execFileSync("docker", args, {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
      timeout: 90_000,
    }).trim();
  const security: string[] = JSON.parse(docker(["info", "--format", "{{json .SecurityOptions}}"]));
  if (!security.some((option) => option.includes("rootless")))
    throw new Error("Licence recovery requires the authorized rootless QA daemon");
  const root = realpathSync(path.resolve(".local-qa/compose-workspace"));
  const containers = ["api", "global-api"].map((service) => {
    const ids = docker([
      "ps",
      "-q",
      "--filter",
      "label=com.docker.compose.project=helivanta-local",
      "--filter",
      `label=com.docker.compose.project.working_dir=${root}`,
      "--filter",
      `label=com.docker.compose.service=${service}`,
    ])
      .split(/\s+/)
      .filter(Boolean);
    if (ids.length !== 1 || !/^[a-f0-9]{12,64}$/.test(ids[0]!))
      throw new Error(`Expected exactly one running task-local ${service}`);
    return {
      service,
      id: ids[0]!,
      before: docker(["inspect", "--format", "{{.State.StartedAt}}", ids[0]!]),
    };
  });
  docker(["restart", ...containers.map((container) => container.id)]);
  return containers.map((container) => {
    const running = docker(["inspect", "--format", "{{.State.Running}}", container.id]);
    const after = docker(["inspect", "--format", "{{.State.StartedAt}}", container.id]);
    if (running !== "true" || after === container.before)
      throw new Error(`Task-local ${container.service} did not restart`);
    return { ...container, after };
  });
}
