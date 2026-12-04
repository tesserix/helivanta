import { createConnection, createServer } from "node:net";

const host = process.env.QA_DOCKER_HOST || "host.docker.internal";
if (!["host.docker.internal", "host.lima.internal"].includes(host)) {
  throw new Error("QA_DOCKER_HOST must name the Docker Desktop/Colima host gateway");
}
// Only the private Compose network can reach these listeners. The host-side
// request guard and kubectl forwards continue to listen on 127.0.0.1 only.
for (const port of [14302, 15432, 14222, 18090, 16379]) {
  createServer((client) => {
    const target = createConnection({ host, port });
    target.on("error", () => client.destroy());
    client.on("error", () => target.destroy());
    target.on("close", () => client.destroy());
    client.on("close", () => target.destroy());
    client.pipe(target).pipe(client);
  }).listen(port, "0.0.0.0");
}
