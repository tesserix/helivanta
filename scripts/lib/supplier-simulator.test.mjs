import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { once } from "node:events";
import { createServer, request } from "node:http";
import { test } from "node:test";
import { createSupplierSimulator } from "./supplier-simulator.mjs";

const profile = "helivanta-synthetic-supplier.v1";
function order() {
  return {
    profile,
    connection_id: randomUUID(),
    order_id: randomUUID(),
    revision: 1,
    lines: [
      { id: randomUUID(), supplier_sku: "TEST-CAPSULE-10", units: "10", unit_code: "capsule" },
    ],
  };
}

async function fixture(t, document, options = {}) {
  const token = randomUUID();
  const simulator = createSupplierSimulator({
    connectionId: document.connection_id,
    token,
    ...options,
  });
  const server = createServer(simulator.handle);
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(
    () =>
      new Promise((resolve, reject) =>
        server.close((error) => (error ? reject(error) : resolve())),
      ),
  );
  const url = `http://127.0.0.1:${server.address().port}/synthetic/v1/orders/${document.order_id}`;
  const headers = { authorization: `Bearer ${token}`, "content-type": "application/json" };
  return {
    simulator,
    server,
    url,
    headers,
    send: (body = document, extra = {}) =>
      fetch(url, { method: "PUT", headers, body: JSON.stringify(body), ...extra }),
  };
}

test("synthetic REST supplier retains one acknowledgement for the exact repeated order", async (t) => {
  const document = order();
  const { send } = await fixture(t, document);
  const first = await send();
  assert.equal(first.status, 201);
  const retained = await first.json();
  assert.equal(retained.synthetic, true);
  assert.equal(retained.profile, profile);
  assert.equal(retained.order_id, document.order_id);
  assert.deepEqual(retained.lines, [
    {
      line_id: document.lines[0].id,
      accepted_units: "10",
      backordered_units: "0",
      rejected_units: "0",
    },
  ]);
  const replay = await send();
  assert.equal(replay.status, 200);
  assert.deepEqual(await replay.json(), retained);
});

test("concurrent duplicate deliveries retain exactly one remote acknowledgement", async (t) => {
  const document = order();
  const { server, url, headers } = await fixture(t, document);
  const requests = [];
  const replies = [];
  for (let index = 0; index < 2; index++) {
    const received = once(server, "request");
    replies.push(
      new Promise((resolve, reject) => {
        const outgoing = request(url, { method: "PUT", headers }, async (incoming) => {
          let body = "";
          for await (const chunk of incoming) body += chunk;
          resolve({ status: incoming.statusCode, body: JSON.parse(body) });
        });
        outgoing.on("error", reject);
        outgoing.write(JSON.stringify(document).slice(0, -1));
        requests.push(outgoing);
      }),
    );
    await received;
  }
  for (const outgoing of requests) outgoing.end("}");
  const results = await Promise.all(replies);
  assert.deepEqual(results.map((result) => result.status).sort(), [200, 201]);
  assert.deepEqual(results[0].body, results[1].body);
});

test("partial acknowledgement keeps accepted, backordered and rejected units separate", async (t) => {
  const document = order();
  const { send } = await fixture(t, document, {
    decideLine: () => ({ accepted_units: "6", backordered_units: "3", rejected_units: "1" }),
  });
  const response = await send();
  assert.equal(response.status, 201);
  assert.deepEqual((await response.json()).lines, [
    {
      line_id: document.lines[0].id,
      accepted_units: "6",
      backordered_units: "3",
      rejected_units: "1",
    },
  ]);
});

function csv(document) {
  return (
    "profile,connection_id,order_id,revision,line_id,supplier_sku,units,unit_code\r\n" +
    document.lines
      .map((line) =>
        [
          document.profile,
          document.connection_id,
          document.order_id,
          document.revision,
          line.id,
          line.supplier_sku,
          line.units,
          line.unit_code,
        ].join(","),
      )
      .join("\r\n") +
    "\r\n"
  );
}

test("defined CSV upload and REST replay share the same remote document identity", async (t) => {
  const document = order();
  const { send, headers } = await fixture(t, document);
  const uploaded = await send(document, {
    headers: { ...headers, "content-type": "text/csv" },
    body: csv(document),
  });
  assert.equal(uploaded.status, 201);
  const receipt = await uploaded.json();
  const replay = await send();
  assert.equal(replay.status, 200);
  assert.deepEqual(await replay.json(), receipt);
});

test("supplier outage rejects before acceptance and recovers without a fabricated receipt", async (t) => {
  const document = order();
  const { simulator, send, url, headers } = await fixture(t, document);
  simulator.setUnavailable(true);
  const outage = await send();
  assert.equal(outage.status, 503);
  simulator.setUnavailable(false);
  assert.equal((await fetch(url, { headers })).status, 404);
  assert.equal((await send()).status, 201);
});

test("lost response after remote acceptance recovers the original acknowledgement", async (t) => {
  const document = order();
  const { simulator, send, url, headers } = await fixture(t, document);
  simulator.dropNextResponse();
  await assert.rejects(send(), /fetch failed/);
  const recovered = await fetch(url, { headers });
  assert.equal(recovered.status, 200);
  const receipt = await recovered.json();
  const replay = await send();
  assert.equal(replay.status, 200);
  assert.deepEqual(await replay.json(), receipt);
});

test("changed content conflicts across transports and preserves the original receipt", async (t) => {
  const document = order();
  const { send, headers, url } = await fixture(t, document);
  const original = await (await send()).json();
  const changed = structuredClone(document);
  changed.lines[0].units = "11";
  assert.equal(
    (
      await send(changed, {
        headers: { ...headers, "content-type": "text/csv" },
        body: csv(changed),
      })
    ).status,
    409,
  );
  assert.deepEqual(await (await fetch(url, { headers })).json(), original);
});

test("missing and wrong test credentials cannot submit or recover a document", async (t) => {
  const document = order();
  const { send, headers, url } = await fixture(t, document);
  for (const authorization of [undefined, "Bearer incorrect-test-credential"]) {
    const denied = {
      "content-type": "application/json",
      ...(authorization ? { authorization } : {}),
    };
    assert.equal((await send(document, { headers: denied })).status, 401);
    assert.equal((await fetch(url, { headers: denied })).status, 401);
  }
  assert.equal((await fetch(url, { headers })).status, 404);
});

test("wrong connection and order scope do not create a remote acknowledgement", async (t) => {
  const document = order();
  const { send, headers, url } = await fixture(t, document);
  assert.equal((await send({ ...document, connection_id: randomUUID() })).status, 404);
  assert.equal((await send({ ...document, order_id: randomUUID() })).status, 404);
  assert.equal((await fetch(url, { headers })).status, 404);
});

for (const [name, change] of [
  [
    "numeric quantity",
    (value) => {
      value.lines[0].units = 10;
    },
  ],
  [
    "fractional quantity",
    (value) => {
      value.lines[0].units = "1.5";
    },
  ],
  [
    "zero quantity",
    (value) => {
      value.lines[0].units = "0";
    },
  ],
  [
    "overflow quantity",
    (value) => {
      value.lines[0].units = "1000000001";
    },
  ],
  [
    "duplicate line",
    (value) => {
      value.lines.push({ ...value.lines[0] });
    },
  ],
  [
    "unknown authority field",
    (value) => {
      value.approved = true;
    },
  ],
  [
    "too many lines",
    (value) => {
      value.lines = Array.from({ length: 101 }, () => ({ ...value.lines[0], id: randomUUID() }));
    },
  ],
]) {
  test(`invalid ${name} is refused without accepting a document`, async (t) => {
    const document = order();
    const { send, headers, url } = await fixture(t, document);
    const invalid = structuredClone(document);
    change(invalid);
    assert.equal((await send(invalid)).status, 400);
    assert.equal((await fetch(url, { headers })).status, 404);
  });
}

test("malformed or oversized uploads and mixed CSV scopes are refused", async (t) => {
  const document = order();
  const { send, headers, url } = await fixture(t, document);
  assert.equal((await send(document, { body: "{" })).status, 400);
  assert.equal((await send(document, { body: "x".repeat(65537) })).status, 413);
  const csvHeaders = { ...headers, "content-type": "text/csv" };
  const different = { ...document, connection_id: randomUUID() };
  const mixed = csv(document) + csv(different).split("\r\n")[1] + "\r\n";
  assert.equal((await send(document, { headers: csvHeaders, body: mixed })).status, 400);
  assert.equal((await fetch(url, { headers })).status, 404);
});

test("invalid simulated allocations cannot silently overfill or underfill the order", async (t) => {
  const document = order();
  const { send, headers, url } = await fixture(t, document, {
    decideLine: () => ({ accepted_units: "11", backordered_units: "0", rejected_units: "0" }),
  });
  assert.equal((await send()).status, 503);
  assert.equal((await fetch(url, { headers })).status, 404);
});

test("maximum exact quantities and line count survive JSON formatting changes", async (t) => {
  const document = order();
  document.lines = Array.from({ length: 100 }, () => ({
    ...document.lines[0],
    id: randomUUID(),
    units: "1000000000",
  }));
  const { send } = await fixture(t, document);
  const original = await send();
  assert.equal(original.status, 201);
  const retained = await original.json();
  assert.equal(retained.lines.length, 100);
  assert.equal(retained.lines[99].accepted_units, "1000000000");
  const reordered = {
    lines: document.lines,
    revision: document.revision,
    order_id: document.order_id,
    connection_id: document.connection_id,
    profile,
  };
  const replay = await send(document, { body: JSON.stringify(reordered, null, 2) });
  assert.equal(replay.status, 200);
  assert.deepEqual(await replay.json(), retained);
});
