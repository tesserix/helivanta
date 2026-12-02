import { describe, expect, it } from "vitest";

import { decideLogin } from "./login-decision";

// #915 spec D3, every row of the /login table and its order.
const TENANT = "11111111-1111-4111-8111-111111111111";
const START = "/api/v1/auth/oidc/start";
const EMAIL = { kind: "redirect", location: `${START}?purpose=email-login` };
const none = { session: false };
const session = { session: true };

describe("decideLogin", () => {
  // #915 C1: a sign-out that did not finish never resumes or starts a
  // session; it renders its own landing whatever else is present.
  it("renders the failed sign-out landing before any other row", () => {
    const failed = { kind: "render", view: "signoutFailed" };
    expect(decideLogin({ signout: "failed" }, none)).toEqual(failed);
    expect(decideLogin({ signout: "failed" }, session)).toEqual(failed);
    expect(
      decideLogin({ signout: "failed", again: "1", workspace: TENANT, start: "1" }, session),
    ).toEqual(failed);
    expect(decideLogin({ signout: "failed" }, { ...session, ended: "signed_out" })).toEqual(failed);
    // Only that value: anything else is not a failure claim.
    expect(decideLogin({ signout: "other" }, none)).toEqual(EMAIL);
  });

  it("renders the credential card for an auth request, whatever else is present", () => {
    expect(decideLogin({ authRequest: "V2_x" }, none)).toEqual({ kind: "render", view: "page" });
    expect(decideLogin({ authRequest: "V2_x", again: "1" }, { ...session, ended: "idle" })).toEqual(
      {
        kind: "render",
        view: "page",
        ended: "idle",
      },
    );
  });

  // #1947 D4: the finder is no sign-in page; an old bookmark is plain /login.
  it("decides ?find=accounts exactly like plain /login", () => {
    expect(decideLogin({ find: "accounts" }, none)).toEqual(EMAIL);
    expect(decideLogin({ find: "accounts" }, session)).toEqual({
      kind: "render",
      view: "session",
    });
    expect(decideLogin({ find: "accounts" }, { ...session, ended: "signed_out" })).toEqual({
      kind: "render",
      view: "page",
      ended: "signed_out",
    });
  });

  it("starts a pinned workspace for ?workspace=<uuid>&start=1", () => {
    expect(decideLogin({ workspace: TENANT, start: "1" }, session)).toEqual({
      kind: "redirect",
      location: `${START}?purpose=workspace-login&tenant=${TENANT}`,
    });
    // A link just clicked starts even right after a sign-out (#915).
    expect(
      decideLogin({ workspace: TENANT, start: "1" }, { ...none, ended: "signed_out" }),
    ).toEqual({ kind: "redirect", location: `${START}?purpose=workspace-login&tenant=${TENANT}` });
  });

  // #1947 D5: a workspace link starts on arrival, as plain /login does.
  it("starts a workspace link without start=1 unless a session just ended", () => {
    const start = {
      kind: "redirect",
      location: `${START}?purpose=workspace-login&tenant=${TENANT}`,
    };
    expect(decideLogin({ workspace: TENANT }, none)).toEqual(start);
    // Only the URL pins it: a session cookie does not change the answer.
    expect(decideLogin({ workspace: TENANT }, session)).toEqual(start);
    // Right after a sign-out or idle teardown the landing's button stays (#847).
    expect(decideLogin({ workspace: TENANT }, { ...session, ended: "idle" })).toEqual({
      kind: "render",
      view: "page",
      ended: "idle",
    });
    expect(decideLogin({ workspace: TENANT }, { ...none, ended: "tampered" })).toEqual({
      kind: "render",
      view: "page",
    });
  });

  it.each([
    "AAAAAAAA-1111-4111-8111-111111111111",
    "other-org",
    "",
    "00000000-0000-0000-0000-000000000000",
    `${TENANT} openid`,
    "https://foreign.example",
  ])("never guesses a workspace the API would refuse: %j", (workspace) => {
    // Rendered, so its button can say why; never a start, never email-login.
    expect(decideLogin({ workspace, start: "1" }, none)).toEqual({ kind: "render", view: "page" });
    expect(decideLogin({ workspace }, none)).toEqual({ kind: "render", view: "page" });
  });

  it("starts email-login for Sign in again without consulting the session", () => {
    expect(decideLogin({ again: "1" }, session)).toEqual(EMAIL);
    expect(decideLogin({ again: "1" }, { ...session, ended: "signed_out" })).toEqual(EMAIL);
  });

  it.each(["signed_out", "idle"] as const)(
    "renders the landing with its wording after a session ended (%s), even with a session cookie",
    (ended) => {
      expect(decideLogin({}, { session: true, ended })).toEqual({
        kind: "render",
        view: "page",
        ended,
      });
    },
  );

  // Fail closed toward the button (#847): an unknown value still means a
  // session just ended, so nothing starts; only the wording is neutral.
  it("treats an unknown session-end value as ended, with neutral wording", () => {
    expect(decideLogin({}, { session: false, ended: "tampered" })).toEqual({
      kind: "render",
      view: "page",
    });
    expect(decideLogin({}, { session: false, ended: "" })).toEqual({
      kind: "render",
      view: "page",
    });
  });

  it("runs the client session check for a session cookie", () => {
    expect(decideLogin({}, session)).toEqual({ kind: "render", view: "session" });
    expect(decideLogin({ start: "1" }, session)).toEqual({ kind: "render", view: "session" });
  });

  it("starts email-login when nothing else applies", () => {
    expect(decideLogin({}, none)).toEqual(EMAIL);
    expect(decideLogin({ start: "1", authRequest: "" }, none)).toEqual(EMAIL);
  });

  it("reads the first of repeated parameters, as the client does", () => {
    expect(decideLogin({ workspace: [TENANT, "other-org"], start: ["1", "0"] }, none)).toEqual({
      kind: "redirect",
      location: `${START}?purpose=workspace-login&tenant=${TENANT}`,
    });
    expect(decideLogin({ again: ["0", "1"] }, session)).toEqual({
      kind: "render",
      view: "session",
    });
  });
});
