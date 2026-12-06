import { createServer } from "node:http";
import { createSupplierSimulator } from "../lib/supplier-simulator.mjs";

if (process.argv.length !== 3 || process.argv[2] !== "--synthetic-test") {
  throw new Error("This counterparty is an explicit synthetic test fixture");
}
let input = "";
for await (const chunk of process.stdin) {
  input += chunk;
  if (Buffer.byteLength(input) > 4096) throw new Error("Synthetic fixture input exceeds its bound");
}
let settings;
try {
  settings = JSON.parse(input);
} catch {
  throw new Error("Invalid synthetic fixture settings");
}
if (
  Object.keys(settings).some(
    (key) => !["connectionId", "token", "dropFirstResponse"].includes(key),
  ) ||
  typeof settings.dropFirstResponse !== "boolean"
)
  throw new Error("Invalid synthetic fixture settings");
const simulator = createSupplierSimulator(settings);
if (settings.dropFirstResponse) simulator.dropNextResponse();
const server = createServer(
  { requestTimeout: 5000, headersTimeout: 5000, keepAliveTimeout: 1000 },
  simulator.handle,
);
server.listen(0, "127.0.0.1", () => {
  process.stdout.write(JSON.stringify({ synthetic: true, port: server.address().port }) + "\n");
});
