import { parseArgs } from "node:util";

export function qaArguments(args) {
  const { values, tokens } = parseArgs({
    args,
    options: {
      readonly: { type: "boolean" },
      write: { type: "boolean" },
      tenant: { type: "string" },
      check: { type: "boolean" },
    },
    tokens: true,
  });
  const names = tokens.map((token) => token.name);
  if (new Set(names).size !== names.length || (values.readonly && values.write))
    throw new Error("Access flags must be unique; choose --readonly or --write");
  if (values.tenant && !values.write) throw new Error("--tenant requires --write");
  if (values.write && !values.tenant) throw new Error("--write requires --tenant <QA tenant UUID>");
  if (
    values.tenant &&
    !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(values.tenant)
  )
    throw new Error("--tenant must be a QA tenant UUID");
  return {
    QA_ACCESS: values.write ? "write" : "readonly",
    ...(values.tenant ? { QA_TENANT_ID: values.tenant } : {}),
  };
}
