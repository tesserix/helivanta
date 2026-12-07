import { realpathSync } from "node:fs";

export function isHostedRetailCheckout(environment = process.env, cwd = process.cwd()) {
  if (
    environment.GITHUB_ACTIONS !== "true" ||
    environment.RUNNER_ENVIRONMENT !== "github-hosted" ||
    environment.GITHUB_REPOSITORY !== "tesserix/helivanta" ||
    environment.DOCKER_HOST !== "unix:///var/run/docker.sock" ||
    !environment.GITHUB_WORKSPACE
  )
    return false;
  try {
    return realpathSync(environment.GITHUB_WORKSPACE) === realpathSync(cwd);
  } catch {
    return false;
  }
}
