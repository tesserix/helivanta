import { execFileSync } from "node:child_process";
import { realpathSync } from "node:fs";
import path from "node:path";

function localDocker() {
  if (!process.env.DOCKER_HOST?.startsWith("unix://"))
    throw new Error("Licence recovery requires the explicitly selected local Unix daemon");
  const docker = (args: string[]) =>
    execFileSync("docker", args, {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
      timeout: 90_000,
    }).trim();
  const security: string[] = JSON.parse(docker(["info", "--format", "{{json .SecurityOptions}}"]));
  let hosted = false;
  if (
    process.env.GITHUB_ACTIONS === "true" &&
    process.env.RUNNER_ENVIRONMENT === "github-hosted" &&
    process.env.GITHUB_REPOSITORY === "tesserix/helivanta" &&
    process.env.DOCKER_HOST === "unix:///var/run/docker.sock" &&
    process.env.GITHUB_WORKSPACE
  ) {
    try {
      hosted = realpathSync(process.env.GITHUB_WORKSPACE) === realpathSync(process.cwd());
    } catch {
      hosted = false;
    }
  }
  if (!security.some((option) => option.includes("rootless")) && !hosted)
    throw new Error("Licence recovery requires rootless QA or the isolated GitHub-hosted checkout");
  return docker;
}

export function readRetailRuntime() {
  const docker = localDocker();
  const root = realpathSync(path.resolve(".local-qa/compose-workspace"));
  const services = ["shell", "identity-owner", "api", "global-api"].map((service) => {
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
    const id = ids[0]!;
    const image = docker(["inspect", "--format", "{{.Image}}", id]);
    const startedAt = docker(["inspect", "--format", "{{.State.StartedAt}}", id]);
    const label = docker([
      "inspect",
      "--format",
      '{{index .Config.Labels "org.opencontainers.image.revision"}}',
      id,
    ]);
    const revision = /^[a-f0-9]{40}$/.test(label) ? label : null;
    return { service, id, image, startedAt, revision };
  });
  const candidateRevision = execFileSync("git", ["rev-parse", "HEAD"], {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
    timeout: 5000,
  }).trim();
  if (!/^[a-f0-9]{40}$/.test(candidateRevision))
    throw new Error("Candidate QA revision unavailable");
  return { candidateRevision, services };
}

export function restartRetailApi() {
  const docker = localDocker();
  const containers = readRetailRuntime().services.filter(
    ({ service }) => service === "api" || service === "global-api",
  );
  docker(["restart", ...containers.map((container) => container.id)]);
  return containers.map((container) => {
    const running = docker(["inspect", "--format", "{{.State.Running}}", container.id]);
    const after = docker(["inspect", "--format", "{{.State.StartedAt}}", container.id]);
    const image = docker(["inspect", "--format", "{{.Image}}", container.id]);
    if (running !== "true" || after === container.startedAt || image !== container.image)
      throw new Error(`Task-local ${container.service} did not restart on its original image`);
    return { ...container, after };
  });
}
