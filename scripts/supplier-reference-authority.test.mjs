import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

const operating = JSON.parse(
  await readFile(new URL("../contracts/operating-assignments.json", import.meta.url), "utf8"),
);
const releases = JSON.parse(
  await readFile(new URL("../contracts/release-capabilities.json", import.meta.url), "utf8"),
);
const choices = "supply.supplier_connection.select";
const privateRead = "supply.supplier_connection.read";
const configure = "supply.supplier_connection.configure";
const evidence = "supply.supplier_transmission.read";
const prepare = "supply.supplier_transmission.prepare";

for (const [product, employer] of [
  ["supply", "supplier"],
  ["pharmacy", "pharmacy"],
]) {
  function duty(role) {
    const key = `${product}.supplier_reference_${role}.v1`;
    const matches = operating.templates.filter((row) => row.key === key);
    assert.equal(matches.length, 1, `missing unique duty ${key}`);
    assert.equal(matches[0].employer_kind, employer);
    return matches[0];
  }

  test(`${employer} reference reader can inspect evidence without sending or private configuration`, () => {
    const permissions = duty("reader").permissions;
    assert.ok(permissions.includes(choices));
    assert.ok(permissions.includes(evidence));
    for (const denied of [prepare, privateRead, configure, "supply.supplier_order.accept"])
      assert.ok(!permissions.includes(denied), `reader unexpectedly grants ${denied}`);
  });

  test(`${employer} reference sender does not acquire configuration or order acceptance`, () => {
    const permissions = duty("sender").permissions;
    assert.ok(permissions.includes(prepare));
    assert.ok(permissions.includes(evidence));
    assert.ok(permissions.includes(choices));
    for (const denied of [privateRead, configure, "supply.supplier_order.accept"])
      assert.ok(!permissions.includes(denied), `sender unexpectedly grants ${denied}`);
  });

  test(`${employer} connection configurator cannot transmit or inspect commercial evidence`, () => {
    const permissions = duty("configurator").permissions;
    assert.ok(permissions.includes(privateRead));
    assert.ok(permissions.includes(configure));
    for (const denied of [
      prepare,
      evidence,
      "supply.supplier_order.read",
      "supply.supplier_order.accept",
    ])
      assert.ok(!permissions.includes(denied), `configurator unexpectedly grants ${denied}`);
  });

  test(`${employer} new reference duties stay behind supplier release availability`, () => {
    for (const role of ["reader", "sender", "configurator"]) {
      const template = duty(role);
      assert.match(template.label, /synthetic/i);
      assert.equal(template.max_validity_hours, 8784);
      const bindings = releases.panels.filter(
        (row) => row.key === `staff.operating.${template.key}`,
      );
      assert.equal(bindings.length, 1);
      assert.equal(bindings[0].capability, "supplier_collaboration");
      for (const permission of template.permissions)
        assert.match(
          permission,
          /^supply\.(supplier_connection|supplier_transmission|supplier_order)\./,
        );
    }
  });

  test(`${employer} existing order acceptors receive no supplier reference authority`, () => {
    const template = operating.templates.find((row) => row.key === `${product}.order_acceptor.v1`);
    assert.ok(template);
    for (const permission of [choices, privateRead, configure, evidence, prepare])
      assert.ok(
        !template.permissions.includes(permission),
        `existing acceptor gained ${permission}`,
      );
  });
}
