import { timingSafeEqual } from "node:crypto";
import { readFileSync } from "node:fs";

const contract = JSON.parse(
  readFileSync(new URL("../../contracts/supplier-exchange.json", import.meta.url), "utf8"),
);
const reference = contract.reference;
export const supplierSimulatorProfile = reference.profile;
const identifier = new RegExp(reference.identifier_pattern, "u");
const quantity = new RegExp(reference.quantity_pattern, "u");
const sku = new RegExp(reference.sku_pattern, "u");
const unit = new RegExp(reference.unit_pattern, "u");
const maximumBytes = reference.maximum_bytes;

function exactFields(value, fields) {
  return (
    value &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    Object.keys(value).length === fields.length &&
    fields.every((field) => Object.hasOwn(value, field))
  );
}

function validDocument(document) {
  if (
    !exactFields(
      document,
      contract.models.ReferenceSupplierDocument.map((field) => field.name),
    ) ||
    document.profile !== supplierSimulatorProfile ||
    !identifier.test(document.connection_id) ||
    !identifier.test(document.order_id) ||
    !Number.isSafeInteger(document.revision) ||
    document.revision < 1 ||
    !Array.isArray(document.lines) ||
    document.lines.length < 1 ||
    document.lines.length > reference.maximum_lines
  )
    return false;
  const seen = new Set();
  return document.lines.every((line) => {
    if (
      !exactFields(
        line,
        contract.models.ReferenceSupplierLine.map((field) => field.name),
      ) ||
      !identifier.test(line.id) ||
      seen.has(line.id) ||
      typeof line.units !== "string" ||
      !quantity.test(line.units) ||
      typeof line.supplier_sku !== "string" ||
      !sku.test(line.supplier_sku) ||
      typeof line.unit_code !== "string" ||
      !unit.test(line.unit_code)
    )
      return false;
    seen.add(line.id);
    return true;
  });
}

function canonicalDocument(document) {
  return JSON.stringify({
    profile: document.profile,
    connection_id: document.connection_id,
    order_id: document.order_id,
    revision: document.revision,
    lines: document.lines.map((line) => ({
      id: line.id,
      supplier_sku: line.supplier_sku,
      units: line.units,
      unit_code: line.unit_code,
    })),
  });
}

function decodeCSV(text) {
  const rows = text.replaceAll("\r\n", "\n").replace(/\n$/, "").split("\n");
  if (
    rows.shift() !==
      "profile,connection_id,order_id,revision,line_id,supplier_sku,units,unit_code" ||
    rows.length < 1 ||
    rows.length > reference.maximum_lines
  ) {
    throw new Error("Invalid synthetic CSV");
  }
  let document;
  for (const row of rows) {
    const fields = row.split(",");
    if (fields.length !== 8 || !/^[1-9][0-9]{0,15}$/.test(fields[3]))
      throw new Error("Invalid synthetic CSV");
    const [profile, connection_id, order_id, revision, id, supplier_sku, units, unit_code] = fields;
    if (!document)
      document = { profile, connection_id, order_id, revision: Number(revision), lines: [] };
    if (
      profile !== document.profile ||
      connection_id !== document.connection_id ||
      order_id !== document.order_id ||
      Number(revision) !== document.revision
    ) {
      throw new Error("Mixed synthetic CSV scope");
    }
    document.lines.push({ id, supplier_sku, units, unit_code });
  }
  return document;
}

function reply(response, status, body) {
  response.writeHead(status, { "content-type": "application/json", "cache-control": "no-store" });
  response.end(JSON.stringify(body));
}

// A test-owned remote supplier, never a Helivanta approval or stock owner.
export function createSupplierSimulator({
  connectionId,
  token,
  decideLine = (line) => ({
    accepted_units: line.units,
    backordered_units: "0",
    rejected_units: "0",
  }),
}) {
  if (
    !identifier.test(connectionId) ||
    typeof token !== "string" ||
    token.length < 16 ||
    token.length > 200
  ) {
    throw new Error("Synthetic supplier requires an explicit connection and test credential");
  }
  const expected = Buffer.from(`Bearer ${token}`);
  const receipts = new Map();
  let unavailable = false;
  let dropResponse = false;
  async function handle(request, response) {
    const supplied = Buffer.from(request.headers.authorization ?? "");
    if (supplied.length !== expected.length || !timingSafeEqual(supplied, expected)) {
      reply(response, 401, { synthetic: true, error: "unauthorized" });
      return;
    }
    if (unavailable) {
      reply(response, 503, { synthetic: true, error: "supplier_unavailable" });
      return;
    }
    const match = /^\/synthetic\/v1\/orders\/([0-9a-f-]+)$/.exec(request.url);
    if (!match || !identifier.test(match[1])) {
      reply(response, 404, { synthetic: true, error: "not_found" });
      return;
    }
    if (request.method === "GET") {
      const retained = receipts.get(match[1]);
      reply(
        response,
        retained ? 200 : 404,
        retained?.receipt ?? { synthetic: true, error: "not_found" },
      );
      return;
    }
    if (request.method !== "PUT") {
      reply(response, 405, { synthetic: true, error: "method_not_allowed" });
      return;
    }
    const mediaType = request.headers["content-type"];
    if (!["application/json", "text/csv"].includes(mediaType)) {
      reply(response, 415, { synthetic: true, error: "unsupported_media_type" });
      return;
    }
    let document;
    try {
      let bytes = 0;
      const chunks = [];
      for await (const chunk of request) {
        bytes += chunk.length;
        if (bytes > maximumBytes) {
          reply(response, 413, { synthetic: true, error: "document_too_large" });
          return;
        }
        chunks.push(chunk);
      }
      const text = new TextDecoder("utf-8", { fatal: true }).decode(Buffer.concat(chunks));
      document = mediaType === "text/csv" ? decodeCSV(text) : JSON.parse(text);
    } catch {
      reply(response, 400, { synthetic: true, error: "invalid_document" });
      return;
    }
    if (!validDocument(document)) {
      reply(response, 400, { synthetic: true, error: "invalid_document" });
      return;
    }
    if (document.connection_id !== connectionId || document.order_id !== match[1]) {
      reply(response, 404, { synthetic: true, error: "not_found" });
      return;
    }
    const intent = canonicalDocument(document);
    const retained = receipts.get(match[1]);
    if (retained) {
      reply(
        response,
        retained.intent === intent ? 200 : 409,
        retained.intent === intent ? retained.receipt : { synthetic: true, error: "changed_order" },
      );
      return;
    }
    if (receipts.size >= 1000) {
      reply(response, 503, { synthetic: true, error: "fixture_capacity" });
      return;
    }
    let lines;
    try {
      lines = document.lines.map((line) => {
        const outcome = decideLine(Object.freeze({ ...line }));
        const keys = ["accepted_units", "backordered_units", "rejected_units"];
        if (
          !exactFields(outcome, keys) ||
          !keys.every(
            (key) =>
              typeof outcome[key] === "string" &&
              (outcome[key] === "0" || quantity.test(outcome[key])),
          ) ||
          keys.reduce((total, key) => total + BigInt(outcome[key]), 0n) !== BigInt(line.units)
        ) {
          throw new Error("Invalid synthetic allocation");
        }
        return { line_id: line.id, ...outcome };
      });
    } catch {
      reply(response, 503, { synthetic: true, error: "invalid_fixture_outcome" });
      return;
    }
    const receipt = {
      synthetic: true,
      profile: supplierSimulatorProfile,
      connection_id: connectionId,
      order_id: document.order_id,
      revision: document.revision,
      lines,
    };
    receipts.set(document.order_id, { intent, receipt });
    if (dropResponse) {
      dropResponse = false;
      response.destroy();
      return;
    }
    reply(response, 201, receipt);
  }
  return {
    handle,
    setUnavailable(value) {
      unavailable = value === true;
    },
    dropNextResponse() {
      dropResponse = true;
    },
  };
}
