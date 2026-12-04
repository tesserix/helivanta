import assert from "node:assert/strict";
import { test } from "node:test";
import { qaDependencyScope } from "./remote-qa.mjs";

const api = {
  QA_SCOPE: "qa_local",
  ADMIN_DATABASE_URL: "postgres://qa_local_owner:synthetic@bridge:15432/qa_local?sslmode=disable",
  APP_DATABASE_URL: "postgres://qa_local_app:synthetic@bridge:15432/qa_local?sslmode=disable",
  SYSTEM_DATABASE_URL: "postgres://qa_local_system:synthetic@bridge:15432/qa_local?sslmode=disable",
  NATS_URL: "nats://qa_local:synthetic@bridge:14222",
  OPENFGA_URL: "http://bridge:18090",
  OPENFGA_STORE: "qa_local",
  VALKEY_URL: "redis://qa_local:synthetic@bridge:16379/1",
  SESSION_SIGNING_KEY: "synthetic",
  ZITADEL_LOGIN_CLIENT_TOKEN: "synthetic",
};

test("full local APIs require isolated scopes on the shared GKE services", () => {
  assert.equal(qaDependencyScope(api), "qa_local");
  for (const mutation of [
    { QA_SCOPE: "helivanta" },
    { ADMIN_DATABASE_URL: "postgres://helivanta_owner:synthetic@bridge:15432/helivanta" },
    { APP_DATABASE_URL: "postgres://helivanta_app:synthetic@bridge:15432/qa_local" },
    {
      APP_DATABASE_URL: "postgres://qa_local_app:synthetic@bridge:15432/qa_local?dbname=helivanta",
    },
    { NATS_URL: "nats://helivanta:synthetic@bridge:14222" },
    { OPENFGA_STORE: "helivanta" },
    { VALKEY_URL: "redis://qa_local:synthetic@bridge:16379/0" },
    { ZITADEL_LOGIN_CLIENT_TOKEN: "" },
  ])
    assert.throws(() => qaDependencyScope({ ...api, ...mutation }));
});
