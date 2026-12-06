import { execFileSync } from "node:child_process";
import { createConnection, createServer, isIPv4 } from "node:net";
import { isHostedRetailCheckout } from "../lib/local-hosted-runtime.mjs";

if (!isHostedRetailCheckout())
  throw new Error("Evidence bridge is restricted to the isolated hosted checkout");
const networks = JSON.parse(
  execFileSync("docker", ["network", "inspect", "bridge"], { encoding: "utf8", timeout: 10_000 }),
);
const host = networks[0]?.IPAM?.Config?.find((config) => isIPv4(config.Gateway))?.Gateway;
if (!host || !/^(10\.|172\.(1[6-9]|2\d|3[01])\.|192\.168\.)/.test(host))
  throw new Error("Hosted private Docker gateway unavailable");
const servers = [];
const connections = new Set();
for (const port of [18910, 18911, 18912, 18913]) {
  const server = createServer((client) => {
    const target = createConnection({ host: "127.0.0.1", port });
    for (const socket of [client, target]) {
      connections.add(socket);
      socket.setTimeout(30_000, () => socket.destroy());
      socket.on("close", () => connections.delete(socket));
      socket.on("error", () => {
        client.destroy();
        target.destroy();
      });
    }
    client.pipe(target).pipe(client);
  });
  server.maxConnections = 64;
  server.on("error", () => process.exit(1));
  server.listen(port, host);
  servers.push(server);
}
for (const signal of ["SIGINT", "SIGTERM"])
  process.once(signal, () => {
    for (const socket of connections) socket.destroy();
    for (const server of servers) server.close();
  });
console.log(
  "Private hosted Docker gateway forwards only the four synthetic evidence ports to loopback",
);
