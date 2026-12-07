import { useState } from "react";
import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { renderWithProviders } from "@helivanta/api/testing";
import {
  DEFAULT_BRANDING,
  PERMISSIONS_CACHE_KEY,
  RENEW_AT_KEY,
  storeRenewAt,
  type Branding,
} from "@helivanta/api";
import { HmsShell } from "./hms-shell";
const workspaceContext = vi.hoisted(() => ({
  kind: "hospital" as "hospital" | "pharmacy" | null,
  isLoading: false,
  error: null,
  refresh: vi.fn(),
}));
beforeEach(() => {
  workspaceContext.kind = "hospital";
  workspaceContext.isLoading = false;
});
// These cases isolate chrome/session behavior. Release refusal and page mounting
// are exercised with the real hook in hms-shell-release.test.tsx.
vi.mock("@helivanta/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@helivanta/api")>()),
  useReleaseCapabilities: () => ({
    available: (key: unknown) => !!key,
    isLoading: false,
    error: null,
    refresh: vi.fn(),
  }),
  useWorkspaceContext: () => workspaceContext,
}));
import { WARNING_LEAD_MS, type IdleTracker } from "./idle-timer";
// Teardown ends in one POST /logout, which ends both sessions server-side and
// sets the session-end cookie (#915 spec D4/D5), then navigates to /login.
const landedOnLogin = () => window.location.href === "/login";

// Wraps the real createIdleTracker so tests can observe what HmsShell
// actually passes to noteDeadline — the shell test previously used a
// fetch stub shaped `{ data: [] }`, under which `new Date(undefined)` is
// silently discarded and the response-body-to-noteDeadline wiring was
// never exercised at all.
const noteDeadlineSpy = vi.hoisted(() => vi.fn());
// Every REAL tracker createIdleTracker() produces, in creation order — lets
// the idle-warning tests drive `noteDeadline` directly the same way a
// `BroadcastChannel` message from another tab would (idle-timer.ts's own
// onmessage handler calls exactly this method), without re-testing
// BroadcastChannel delivery itself (already covered in idle-timer.test.ts).
// HmsShell reads the path itself (#1091); each test sets it before rendering.
const pathname = vi.hoisted(() => ({ current: "/" }));
vi.mock("next/navigation", () => ({
  usePathname: () => pathname.current,
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
}));

const createdTrackers = vi.hoisted(() => [] as IdleTracker[]);
vi.mock("./idle-timer", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./idle-timer")>();
  return {
    ...actual,
    createIdleTracker: (handlers: Parameters<typeof actual.createIdleTracker>[0]) => {
      const tracker = actual.createIdleTracker(handlers);
      createdTrackers.push(tracker);
      return {
        ...tracker,
        noteDeadline: (d: Date) => {
          noteDeadlineSpy(d);
          tracker.noteDeadline(d);
        },
      };
    },
  };
});

function seedCache(permissions: string[]) {
  window.localStorage.setItem(
    PERMISSIONS_CACHE_KEY,
    JSON.stringify({
      subject: "doc",
      tenantId: "tenant-a",
      permissions,
      storedAt: Date.now(),
    }),
  );
}

function grantPharmacyPages() {
  const permissions = ["pharmacy.dispense.read", "pharmacy.stock.read"];
  seedCache(permissions);
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ data: permissions, subject: "doc", tenant_id: "tenant-a" }),
    }),
  );
}

// Sign out lives in the account menu (#1428).
async function signOut(user: ReturnType<typeof renderWithProviders>["user"]) {
  await user.click(screen.getByRole("button", { name: /^Account/ }));
  await user.click(await screen.findByRole("button", { name: "Sign out" }));
}

describe("HmsShell", () => {
  it("keeps the account and session in a dedicated documentation reader", async () => {
    pathname.current = "/docs/pharmacy/stock";
    grantPharmacyPages();
    renderWithProviders(
      <HmsShell>
        <p>Protected stock guide</p>
      </HmsShell>,
    );
    expect(screen.getByText("Protected stock guide")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Back to workspace" })).toHaveAttribute(
      "href",
      "/dashboard",
    );
    expect(screen.queryByRole("navigation", { name: "Zones" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Account/ })).toBeInTheDocument();
    expect(createdTrackers.length).toBeGreaterThan(0);
  });
  it("notifies other tabs before waiting for remote logout", async () => {
    let complete: () => void = () => {};
    const pending = new Promise<Response>((resolve) => {
      complete = () => resolve(Response.json({ ok: true }));
    });
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) =>
        url === "/logout" ? pending : Promise.resolve(new Response(JSON.stringify({ data: [] }))),
      ),
    );
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);
    try {
      await signOut(user);
      expect(window.localStorage.getItem("hms.session-change.v1")).not.toBeNull();
      expect(landedOnLogin()).toBe(false);
    } finally {
      complete();
    }
    await waitFor(() => expect(landedOnLogin()).toBe(true));
  });
  beforeEach(() => {
    window.localStorage.clear();
    window.sessionStorage.clear();
    vi.restoreAllMocks();
    noteDeadlineSpy.mockReset();
    createdTrackers.length = 0;
    pathname.current = "/dashboard";
    // Deliberately different from the seeded cache: the two prove
    // different things. If the stub matched the cache, `Lab` would render
    // whether or not the cache was ever read, since the network response
    // would paint the same zone anyway.
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({
          data: ["pharmacy.dispense.read"],
          subject: "doc",
          tenant_id: "tenant-a",
        }),
      }),
    );
    // Sign-out ends in a hard navigation to /login (packages/ui/src/hms-shell.tsx),
    // which jsdom does not implement; stub it so that step is observable
    // instead of throwing "Not implemented: navigation".
    vi.stubGlobal("location", { ...window.location, href: "" });
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  // Proves the cache is actually read on first paint (not just present in
  // storage): the cache and the network stub grant different permissions,
  // and the zone visible immediately is the cached one, not the network
  // one — usePermissions paints from cache before the fetch resolves.
  it("paints the cached zone before the network response arrives", async () => {
    seedCache(["lab.order.read"]);
    renderWithProviders(<HmsShell>content</HmsShell>);

    expect(screen.getByLabelText("Lab")).toBeInTheDocument();
  });

  // The footer is chrome: pages no longer render it themselves (#1091).
  it("renders the Powered by footer around the page content", () => {
    renderWithProviders(<HmsShell>content</HmsShell>);

    expect(screen.getByText(/Powered by/)).toBeInTheDocument();
  });

  // "/" is the public landing page, so the in-app home link targets the dashboard.
  it("links the rail logo to the dashboard, not the public homepage", () => {
    pathname.current = "/dashboard";
    renderWithProviders(<HmsShell>content</HmsShell>);

    expect(screen.getByRole("link", { name: "Helivanta home" })).toHaveAttribute(
      "href",
      "/dashboard",
    );
  });

  // A shared hospital terminal must not show the next user the previous
  // user's nav, so signing out drops the cached set.
  it("clears the cached permissions when signing out", async () => {
    seedCache(["lab.order.read"]);
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);

    await signOut(user);

    expect(window.localStorage.getItem(PERMISSIONS_CACHE_KEY)).toBeNull();
  });

  // Regresses #781: EVERY app — every zone, not only the shell — must
  // revoke the Helivanta session AND end Zitadel's own SSO session by
  // default. Both happen on the server behind POST /logout (#915 spec D4).
  it("POSTs to /logout as a sign-out, then lands on /login, when no onSignOut is supplied", async () => {
    const fetchMock = vi.fn(async () => Response.json({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);

    await signOut(user);

    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith("/logout", { method: "POST" }));
    // A deliberate sign-out is the plain POST, never ?ended=idle or none:
    // the route words it "signed out" (#915 spec D5).
    expect(fetchMock).not.toHaveBeenCalledWith(
      expect.stringContaining("/logout?"),
      expect.anything(),
    );
    await waitFor(() => expect(landedOnLogin()).toBe(true));
    expect(window.localStorage.getItem("hms.session-change.v1")).not.toBeNull();
  });

  // #781's rule is that a signed-out session must not be reconstructable
  // from anything the browser kept, and #916 Task 4 gave the browser one
  // more thing to keep: the server's renewal schedule
  // (packages/api's renew-schedule.ts). It is not a credential and holds no
  // PHI, so leaving it was never a vulnerability — it is cleared so the
  // property holds with no exceptions, and asserted HERE because the unit
  // test on clearRenewAt() proves only that the function works, not that
  // sign-out ever calls it.
  it("drops the stored renewal schedule on sign-out", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json({ ok: true })),
    );
    storeRenewAt(new Date(Date.now() + 60_000).toISOString());
    expect(window.sessionStorage.getItem(RENEW_AT_KEY)).not.toBeNull();

    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);
    await signOut(user);

    await waitFor(() => expect(window.sessionStorage.getItem(RENEW_AT_KEY)).toBeNull());
  });

  // #915 C1: a sign-out the shell did not confirm must never land on plain
  // /login, whose session check could resume the previous person's
  // session. It lands on the failure landing, which never checks one.
  it.each([
    [
      "a 502",
      () => vi.fn(async () => Response.json({ error: "sign_out_failed" }, { status: 502 })),
    ],
    ["a 200 without confirmation", () => vi.fn(async () => Response.json({}))],
    ["an unreachable /logout", () => vi.fn().mockRejectedValue(new TypeError("Failed to fetch"))],
  ])("lands on the failed sign-out landing after %s", async (_name, fetcher) => {
    vi.stubGlobal("fetch", fetcher());
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);

    await signOut(user);

    await waitFor(() => expect(window.location.href).toBe("/login?signout=failed"));
  });

  // A caller that DOES supply onSignOut (an extension point this package
  // still offers, even though shell no longer needs it — see the prop's
  // doc comment) must have it run instead of the built-in default, and
  // HmsShell must NOT also navigate itself: a redirect onSignOut starts
  // would be raced and cancelled by a same-origin `/login` navigation
  // right after (see handleSignOut's doc comment).
  it("runs the supplied onSignOut instead of the default POST, and never navigates itself", async () => {
    // renderWithProviders mounts usePermissions too, which fetches
    // /api/v1/iam/me/permissions on its own regardless of sign-out; the
    // assertion below only cares whether /logout specifically was hit.
    const fetchMock = vi
      .fn()
      .mockResolvedValue({ ok: true, status: 200, json: async () => ({ data: [] }) });
    vi.stubGlobal("fetch", fetchMock);
    let resolveSignOut: () => void = () => {};
    const onSignOut = vi.fn(
      () =>
        new Promise<void>((resolve) => {
          resolveSignOut = resolve;
        }),
    );
    const { user } = renderWithProviders(<HmsShell onSignOut={onSignOut}>content</HmsShell>);

    await signOut(user);

    expect(onSignOut).toHaveBeenCalledTimes(1);
    expect(window.location.href).toBe("");
    expect(fetchMock).not.toHaveBeenCalledWith("/logout", { method: "POST" });

    resolveSignOut();
    await waitFor(() => expect(onSignOut).toHaveResolved());
    // Still no navigation from HmsShell itself, even after onSignOut
    // resolves — ownership of navigation stayed with onSignOut the whole
    // time.
    expect(window.location.href).toBe("");
  });

  // #848 D4/D7: every app that renders HmsShell tracks interaction and
  // reports it to the activity endpoint, not only the shell's dashboard.
  describe("idle activity tracking", () => {
    it("POSTs to the activity endpoint on a qualifying interaction", async () => {
      const fetchMock = vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({ data: [] }),
      });
      vi.stubGlobal("fetch", fetchMock);
      renderWithProviders(<HmsShell>content</HmsShell>);

      window.dispatchEvent(new Event("keydown"));

      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith(
          "/api/v1/auth/session/activity",
          expect.objectContaining({ method: "POST" }),
        ),
      );
    });

    // The single most important guarantee here (spec "Errors and failure
    // handling"): a transient failure on this background ping must never
    // end the session. Only the server-side idle_deadline may do that.
    it("does not sign the user out when the activity call fails", async () => {
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          return Promise.reject(new Error("network down"));
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      renderWithProviders(<HmsShell>content</HmsShell>);

      window.dispatchEvent(new Event("keydown"));

      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith(
          "/api/v1/auth/session/activity",
          expect.objectContaining({ method: "POST" }),
        ),
      );
      // Give the rejected promise's .catch() a turn, then assert nothing
      // resembling sign-out/teardown happened.
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(fetchMock).not.toHaveBeenCalledWith("/logout", { method: "POST" });
      expect(window.location.href).toBe("");
    });

    // Previously uncovered: the shell test's default fetch stub returns
    // `{ data: [] }`, under which `new Date(undefined)` is silently
    // discarded and this path is never actually exercised.
    it("passes the activity response's idle_deadline through to the tracker's noteDeadline", async () => {
      const returnedDeadline = "2026-08-16T12:34:56.000Z";
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          return Promise.resolve({
            ok: true,
            status: 200,
            json: async () => ({ idle_deadline: returnedDeadline }),
          });
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      renderWithProviders(<HmsShell>content</HmsShell>);

      window.dispatchEvent(new Event("keydown"));

      await waitFor(() => expect(noteDeadlineSpy).toHaveBeenCalledWith(new Date(returnedDeadline)));
    });
  });

  // #848 task 6 (D5): the warning modal itself, and the gap task 5
  // deliberately left open — see hms-shell.tsx's comment on the mount
  // effect for why seeding on mount is treated as a legitimate
  // interaction rather than a workaround.
  describe("idle warning modal", () => {
    function stubActivityFetch(deadlines: () => Date) {
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          return Promise.resolve({
            ok: true,
            status: 200,
            json: async () => ({ idle_deadline: deadlines().toISOString() }),
          });
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      return fetchMock;
    }

    // Closes the gap recorded in hms-shell.tsx: without this, a terminal
    // that is loaded and never touched gets no client-side schedule at
    // all — no warning, ever — since noteDeadline only ever learns a
    // deadline from a successful activity response.
    it("reports activity on mount, before any interaction, so an untouched terminal still gets a schedule", async () => {
      const fetchMock = stubActivityFetch(() => new Date(Date.now() + 15 * 60_000));
      renderWithProviders(<HmsShell>content</HmsShell>);

      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith(
          "/api/v1/auth/session/activity",
          expect.objectContaining({ method: "POST" }),
        ),
      );
      // No dispatchEvent anywhere above — this call can only have come
      // from the mount effect itself.
    });

    it("shows the warning dialog with a live countdown once the deadline reaches the lead time", async () => {
      vi.useFakeTimers();
      const deadline = new Date(Date.now() + WARNING_LEAD_MS + 5_000);
      stubActivityFetch(() => deadline);
      renderWithProviders(<HmsShell>content</HmsShell>);

      // Let the mount-seeded activity call resolve and its
      // .then(noteDeadline) run, which schedules onWarn ~5s out.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

      await act(async () => {
        await vi.advanceTimersByTimeAsync(5_000);
      });

      const dialog = screen.getByRole("dialog");
      expect(dialog).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /stay signed in/i })).toBeInTheDocument();
      // onWarn fires WARNING_LEAD_MS before the deadline (that's the
      // whole point of the lead time), so the countdown reads ~2:00 the
      // instant it appears.
      expect(dialog).toHaveTextContent(/2:00|1:59/);

      // The countdown is a display DERIVED from the deadline on every
      // tick, not a locally-decremented counter (spec's error-handling
      // rule) — ticking fake time forward must move the displayed value
      // down by roughly the same amount, proving it is actually reading
      // `deadline - Date.now()` each second rather than a value computed
      // once when the modal opened.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(90_000);
      });
      expect(dialog).toHaveTextContent(/0:3\d/);
    });

    it("extends the session and hides the modal when Stay signed in is pressed", async () => {
      vi.useFakeTimers();
      const deadline = new Date(Date.now() + WARNING_LEAD_MS + 1_000);
      const fetchMock = stubActivityFetch(() => deadline);
      renderWithProviders(<HmsShell>content</HmsShell>);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(1_000);
      });
      expect(screen.getByRole("dialog")).toBeInTheDocument();
      const callsBeforeStay = fetchMock.mock.calls.filter((c) =>
        String(c[0]).includes("/auth/session/activity"),
      ).length;

      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /stay signed in/i }));
        await vi.advanceTimersByTimeAsync(0);
      });

      // Dismissing via the button must call the SAME activity endpoint
      // that a qualifying interaction would — not merely hide the modal
      // (item 6: hiding without extending leaves the clinician believing
      // they are safe while the deadline keeps counting down).
      const callsAfterStay = fetchMock.mock.calls.filter((c) =>
        String(c[0]).includes("/auth/session/activity"),
      ).length;
      expect(callsAfterStay).toBeGreaterThan(callsBeforeStay);
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    // D5: "Another tab may have extended the session, in which case the
    // modal must not appear at all." Drives the REAL tracker's
    // `noteDeadline` directly — exactly the call idle-timer.ts's own
    // BroadcastChannel `onmessage` handler makes on a message from
    // another tab (already unit-tested in idle-timer.test.ts) — so this
    // proves HmsShell's onWarn wiring actually respects that
    // cancellation end to end, rather than assuming it because the
    // lower-level module does.
    it("does not show the warning if the deadline was already extended before the lead time was reached", async () => {
      vi.useFakeTimers();
      const shortDeadline = new Date(Date.now() + WARNING_LEAD_MS + 5_000);
      stubActivityFetch(() => shortDeadline);
      renderWithProviders(<HmsShell>content</HmsShell>);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      expect(createdTrackers).toHaveLength(1);

      // Simulate another tab's activity extending the session well past
      // the original deadline — the same call idle-timer.ts's
      // BroadcastChannel handler makes on receipt of another tab's
      // message.
      const extensionAt = Date.now();
      const extendedDeadline = new Date(extensionAt + 20 * 60_000);
      act(() => {
        createdTrackers[0]?.noteDeadline(extendedDeadline);
      });

      // Advance well past where the ORIGINAL deadline's warning would
      // have fired.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(10_000);
      });

      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

      // CRITICAL review finding: it is not enough that the ORIGINAL
      // warning was suppressed — the EXTENDED deadline gets its own
      // warning later, and that one must render the correct ~2:00, not
      // 0:00. A component that mirrored the deadline into its own ref
      // (written only from THIS tab's own activity responses) would
      // still hold the stale, already-past original deadline here, and
      // Math.max(0, ...) would floor a negative remainder to 0:00 — a
      // warning that claims the session is already gone while 2 real
      // minutes remain.
      const remainingToExtendedWarn = extendedDeadline.getTime() - WARNING_LEAD_MS - Date.now();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(remainingToExtendedWarn);
      });

      const dialog = screen.getByRole("dialog");
      expect(dialog).toHaveTextContent(/2:00|1:59/);
      expect(dialog).not.toHaveTextContent(/0:00/);
    });

    // Important review finding — D5's "or any interaction … the modal
    // closes" was unimplemented: only the Stay button cleared the
    // warning, so a qualifying keydown/scroll while the modal was open
    // extended the session server-side but left the modal counting down
    // to 0:00 and sitting there forever (onExpire is still a stub). A
    // frozen modal over a live session teaches clinicians to ignore it —
    // worse than never warning them.
    it("clears the warning when a qualifying interaction extends the session while it is open", async () => {
      vi.useFakeTimers();
      let activityCalls = 0;
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          activityCalls += 1;
          // First call (the mount seed) returns a deadline just past the
          // warning lead time, so the modal opens quickly. A LATER call
          // (the in-modal keydown below) returns a deadline a full 15
          // minutes out, as a genuine extension would.
          const d =
            activityCalls === 1
              ? new Date(Date.now() + WARNING_LEAD_MS + 65_000)
              : new Date(Date.now() + 15 * 60_000);
          return Promise.resolve({
            ok: true,
            status: 200,
            json: async () => ({ idle_deadline: d.toISOString() }),
          });
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      renderWithProviders(<HmsShell>content</HmsShell>);

      // 65s: past both the warn point (WARNING_LEAD_MS + 65s - WARNING_LEAD_MS
      // = 65s) AND the mount seed's debounce window (60s), so the
      // keydown below is a genuine, undebounced qualifying interaction.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(65_000);
      });
      expect(screen.getByRole("dialog")).toBeInTheDocument();

      await act(async () => {
        window.dispatchEvent(new Event("keydown"));
        await vi.advanceTimersByTimeAsync(0);
      });

      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    // Same finding, the cross-tab path: another tab's broadcast extending
    // the deadline while THIS tab's modal is already open must also
    // clear it, not just prevent a not-yet-shown one from appearing (the
    // earlier test above).
    it("clears the warning when another tab's broadcast extends the deadline while it is open", async () => {
      vi.useFakeTimers();
      const deadline = new Date(Date.now() + WARNING_LEAD_MS + 1_000);
      stubActivityFetch(() => deadline);
      renderWithProviders(<HmsShell>content</HmsShell>);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(1_000);
      });
      expect(screen.getByRole("dialog")).toBeInTheDocument();

      const extended = new Date(Date.now() + 20 * 60_000);
      act(() => {
        createdTrackers[0]?.noteDeadline(extended);
      });

      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    // Important review finding: the mount seed call reported activity to
    // the server but never advanced the tracker's OWN debounce clock, so
    // a qualifying interaction moments after mount (a clinician who
    // starts typing or scrolling right away) fired a SECOND, redundant
    // POST within the same debounce window — against the narrowly
    // budgeted `Tight` rate-limit bucket the activity endpoint uses.
    it("does not fire a second activity POST for a qualifying interaction immediately after the mount seed", async () => {
      vi.useFakeTimers();
      const fetchMock = stubActivityFetch(() => new Date(Date.now() + 15 * 60_000));
      renderWithProviders(<HmsShell>content</HmsShell>);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(0);
      });
      const callsAfterMount = fetchMock.mock.calls.filter((c) =>
        String(c[0]).includes("/auth/session/activity"),
      ).length;
      expect(callsAfterMount).toBe(1);

      await act(async () => {
        window.dispatchEvent(new Event("keydown"));
        await vi.advanceTimersByTimeAsync(0);
      });
      const callsAfterKeydown = fetchMock.mock.calls.filter((c) =>
        String(c[0]).includes("/auth/session/activity"),
      ).length;
      expect(callsAfterKeydown).toBe(1);
    });
  });

  // #848 task 7 (D6): ending THIS browser's session on idle expiry, from
  // BOTH triggers the spec requires — the client's own onExpire timer and
  // the server's 401 `session_idle` refusal.
  describe("idle session teardown (D6)", () => {
    function stubActivityFetch(deadlines: () => Date) {
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          return Promise.resolve({
            ok: true,
            status: 200,
            json: async () => ({ idle_deadline: deadlines().toISOString() }),
          });
        }
        if (url.startsWith("/logout")) {
          return Promise.resolve(Response.json({ ok: true }));
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      return fetchMock;
    }

    it("ends this browser's session when the client's own onExpire timer fires", async () => {
      vi.useFakeTimers();
      // A deadline close enough that the SAME advance clears both the
      // warn point (max(0, deadline - WARNING_LEAD_MS - now), floored at
      // 0 here since 5s < WARNING_LEAD_MS) and the deadline itself.
      const fetchMock = stubActivityFetch(() => new Date(Date.now() + 5_000));
      renderWithProviders(<HmsShell>content</HmsShell>);

      // Two advances: the first crosses the deadline and fires onExpire,
      // whose async body (fetch("/logout?ended=idle") → navigate)
      // resolves purely through microtasks the fake-timer flush already
      // drains; the second is a zero-length flush for any leftover tick.
      await act(async () => {
        await vi.advanceTimersByTimeAsync(5_000);
        await vi.advanceTimersByTimeAsync(0);
      });

      // A client timer reaching the deadline IS idle expiry — see
      // hms-shell.tsx's onExpire comment. The route sets the idle wording
      // from ?ended=idle (app/logout/route.ts, tested there).
      expect(fetchMock).toHaveBeenCalledWith("/logout?ended=idle", { method: "POST" });
      expect(landedOnLogin()).toBe(true);
    });

    // The idle path is the SECOND of the three teardown paths that must
    // leave nothing of this session in the browser
    // (packages/api/src/renew-schedule.ts's clearRenewAt comment lists all
    // three). Only the sign-out path was asserted before this — and a
    // component that cleared on sign-out but not on idle timeout would
    // have passed every existing test while leaving the previous
    // clinician's renewal schedule behind on a ward terminal that timed
    // out unattended, which is the very scenario #848 is about.
    it("drops the stored renewal schedule and cached permissions when the idle timer expires", async () => {
      vi.useFakeTimers();
      storeRenewAt(new Date(Date.now() + 60_000).toISOString());
      expect(window.sessionStorage.getItem(RENEW_AT_KEY)).not.toBeNull();
      // The permissions cache lives in localStorage (permissions-cache.ts),
      // not sessionStorage, so it survives a tab close and must be
      // dropped explicitly here too — otherwise the previous clinician's
      // cached permission set would survive an idle timeout on a shared
      // ward terminal, exactly the leak #848's idle timeout exists to
      // prevent.
      seedCache(["patients:read"]);
      expect(window.localStorage.getItem(PERMISSIONS_CACHE_KEY)).not.toBeNull();
      stubActivityFetch(() => new Date(Date.now() + 5_000));
      renderWithProviders(<HmsShell>content</HmsShell>);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(5_000);
        await vi.advanceTimersByTimeAsync(0);
      });

      expect(
        window.sessionStorage.getItem(RENEW_AT_KEY),
        "an idle timeout ends the session, so the schedule it left behind goes with it",
      ).toBeNull();
      expect(
        window.localStorage.getItem(PERMISSIONS_CACHE_KEY),
        "an idle timeout ends the session, so the cached permission set it left behind goes with it",
      ).toBeNull();
    });

    // The only call teardown makes beyond the activity seed is the shell's
    // own POST /logout?ended=idle, which ends this session alone (#848 D6).
    it("makes no call on expiry beyond POST /logout?ended=idle", async () => {
      vi.useFakeTimers();
      const fetchMock = stubActivityFetch(() => new Date(Date.now() + 5_000));
      renderWithProviders(<HmsShell>content</HmsShell>);

      await act(async () => {
        await vi.advanceTimersByTimeAsync(5_000);
        await vi.advanceTimersByTimeAsync(0);
      });

      expect(landedOnLogin()).toBe(true);
      // POSTs beyond the mount seed's activity call: exactly one, to
      // same-origin /logout — nothing resembling a subject-wide revoke
      // endpoint.
      const postCallsOtherThanActivity = fetchMock.mock.calls.filter((c) => {
        const url = typeof c[0] === "string" ? c[0] : c[0].toString();
        const init = c[1] as RequestInit | undefined;
        return init?.method === "POST" && !url.includes("/auth/session/activity");
      });
      expect(postCallsOtherThanActivity).toHaveLength(1);
      expect(postCallsOtherThanActivity[0]?.[0]).toBe("/logout?ended=idle");
    });

    // The other trigger: a 401 `session_idle` from the activity endpoint
    // means the session is ALREADY gone server-side — spec "Errors and
    // failure handling" says run D6's teardown immediately rather than
    // waiting for this tab's own timer, which matters for a laptop that
    // slept through the deadline and never ran its own onExpire at all.
    it("ends this browser's session when the activity endpoint answers 401", async () => {
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          return Promise.resolve({
            ok: false,
            status: 401,
            json: async () => ({ error: "session_idle", message: "session expired" }),
          });
        }
        if (url.startsWith("/logout")) {
          return Promise.resolve(Response.json({ ok: true }));
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      renderWithProviders(<HmsShell>content</HmsShell>);

      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith("/logout?ended=idle", { method: "POST" }),
      );
      await waitFor(() => expect(landedOnLogin()).toBe(true));
    });

    // #848 D6: idle teardown never lands on the failed sign-out page. Its
    // token is already refused by its own deadline, so nothing can resume
    // it, and that page's retry would revoke every session of the person.
    it("lands on the inactivity landing even when the idle teardown is unconfirmed", async () => {
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          return Promise.resolve({
            ok: false,
            status: 401,
            json: async () => ({ error: "session_idle", message: "session expired" }),
          });
        }
        if (url.startsWith("/logout")) {
          return Promise.resolve(Response.json({ error: "sign_out_failed" }, { status: 502 }));
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      renderWithProviders(<HmsShell>content</HmsShell>);

      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith("/logout?ended=idle", { method: "POST" }),
      );
      await waitFor(() => expect(landedOnLogin()).toBe(true));
    });

    // Important review finding: tearing down is correct for ANY 401 (the
    // session really is gone), but the WORDING is not — a 401 caused by
    // #781's revocation watermark or an ordinary lapsed `exp` is not
    // inactivity, and claiming it is sends the clinician looking for the
    // wrong explanation. Only `ApiError.code === "session_idle"` may set
    // the idle wording; teardown must still run (this-browser teardown is
    // still correct), just with ?ended=none, so /login falls back to its
    // neutral greeting rather than either specific claim.
    it("tears down on a differently-coded 401 but does not claim inactivity", async () => {
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          return Promise.resolve({
            ok: false,
            status: 401,
            json: async () => ({ error: "revoked", message: "session revoked" }),
          });
        }
        if (url.startsWith("/logout")) {
          return Promise.resolve(Response.json({ ok: true }));
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      renderWithProviders(<HmsShell>content</HmsShell>);

      // Teardown ran, but with no wording — neither is true here.
      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith("/logout?ended=none", { method: "POST" }),
      );
      await waitFor(() => expect(landedOnLogin()).toBe(true));
    });

    // A transient failure (network error, 5xx, rate limit) must NEVER
    // trigger teardown — only a 401 does. This is the discriminating
    // assertion for the `err.status === 401` check: a mutation that
    // dropped the status guard (teardown on ANY activity failure) would
    // pass every other test in this file but fail this one, since a 500
    // here must leave the session alone.
    it("does not tear down the session on a non-401 activity failure", async () => {
      const fetchMock = vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = typeof input === "string" ? input : input.toString();
        if (url.includes("/auth/session/activity")) {
          return Promise.resolve({
            ok: false,
            status: 500,
            json: async () => ({ error: "internal", message: "server error" }),
          });
        }
        return Promise.resolve({ ok: true, status: 200, json: async () => ({ data: [] }) });
      });
      vi.stubGlobal("fetch", fetchMock);
      renderWithProviders(<HmsShell>content</HmsShell>);

      await waitFor(() =>
        expect(fetchMock).toHaveBeenCalledWith(
          "/api/v1/auth/session/activity",
          expect.objectContaining({ method: "POST" }),
        ),
      );
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(fetchMock).not.toHaveBeenCalledWith("/logout", { method: "POST" });
      expect(landedOnLogin()).toBe(false);
    });
  });
});

describe("expandable navigation", () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({
          data: ["patient.read", "lab.order.read"],
          subject: "doc",
          tenant_id: "tenant-a",
        }),
      }),
    );
  });
  afterEach(() => vi.unstubAllGlobals());
  it("shows zone labels and preserves the expanded preference", async () => {
    seedCache(["patient.read", "lab.order.read"]);
    pathname.current = "/patients";
    const { user, unmount } = renderWithProviders(<HmsShell>content</HmsShell>);
    await user.click(screen.getByRole("button", { name: "Expand navigation" }));
    const navigation = screen.getByRole("navigation", { name: "Zones" });
    expect(navigation).toHaveTextContent("Patients");
    expect(navigation).toHaveTextContent("Lab");
    expect(screen.getByRole("button", { name: "Collapse navigation" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    expect(window.localStorage.getItem("hms.navigation.open")).toBe("1");
    unmount();
    pathname.current = "/patients";
    renderWithProviders(<HmsShell>content</HmsShell>);
    expect(await screen.findByRole("button", { name: "Collapse navigation" })).toBeInTheDocument();
  });
  it("keeps navigation usable when preference storage is unavailable", async () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage unavailable");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("storage unavailable");
    });
    pathname.current = "/patients";
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);
    await user.click(screen.getByRole("button", { name: "Expand navigation" }));
    expect(screen.getByRole("button", { name: "Collapse navigation" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    // The fallback lives in module state; leave it collapsed for later tests.
    await user.click(screen.getByRole("button", { name: "Collapse navigation" }));
    vi.restoreAllMocks();
  });

  // #1091 D3: the shell reads the path itself, and a page nested below a
  // panel link marks that link, the longest match, as the current one.
  it("marks the longest matching panel link current on a nested path", () => {
    seedCache(["emergency.base.read", "emergency.crew.read"]);
    pathname.current = "/emergency/bases/b/cases/c";
    renderWithProviders(<HmsShell>content</HmsShell>);

    const panel = screen.getByRole("navigation", { name: "EmergencyConnect" });
    const current = panel.querySelectorAll('[aria-current="page"]');
    expect(current).toHaveLength(1);
    expect(current[0]).toHaveAccessibleName("Operating bases & reports");
  });

  // #1366: a zone that declares full width drops the cap on every page,
  // the Overview too; other zones keep it. main is a size container, so
  // lists lay out by the space they have.
  it("drops the content cap on every page of a full-width zone, and only there", () => {
    seedCache(["pharmacy.catalogue.read", "pharmacy.accounts.read", "patient.read"]);
    for (const path of [
      "/pharmacy/accounts",
      "/pharmacy",
      "/dashboard",
      "/workforce",
      "/workforce/setup",
      "/workforce/access",
      "/workforce/payroll-setup",
    ]) {
      pathname.current = path;
      const { unmount } = renderWithProviders(<HmsShell>content</HmsShell>);
      const wrapper = screen.getByText("content");
      expect(wrapper).toHaveAttribute("data-width", "full");
      expect(wrapper.className).not.toContain("max-w-6xl");
      expect(wrapper.closest("main")?.className).toContain("@container/main");
      unmount();
    }

    pathname.current = "/patients";
    renderWithProviders(<HmsShell>content</HmsShell>);
    expect(screen.getByText("content")).toHaveAttribute("data-width", "capped");
    expect(screen.getByText("content").className).toContain("max-w-6xl");
  });

  // #1091: one layout owns the shell, so a navigation is a re-render with a
  // new path, never a remount. The open idle warning and its tracker must
  // survive it.
  it("keeps the idle warning across a pathname change", async () => {
    vi.useFakeTimers();
    const deadline = new Date(Date.now() + WARNING_LEAD_MS + 5_000);
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation(async (url: string) => ({
        ok: true,
        status: 200,
        json: async () =>
          String(url).includes("/auth/session/activity")
            ? { idle_deadline: deadline.toISOString() }
            : {
                data: ["pharmacy.dispense.read", "lab.order.read"],
                subject: "doc",
                tenant_id: "tenant-a",
              },
      })),
    );
    let navigate: (path: string) => void = () => {};
    function Workspace() {
      const [, setPath] = useState(pathname.current);
      navigate = (path) => {
        pathname.current = path;
        setPath(path);
      };
      return <HmsShell>content</HmsShell>;
    }
    createdTrackers.length = 0;
    pathname.current = "/pharmacy";
    renderWithProviders(<Workspace />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5_000);
    });
    expect(screen.getByRole("dialog")).toBeInTheDocument();

    const trackerBeforeNavigation = createdTrackers[0];
    act(() => navigate("/lab"));

    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(createdTrackers).toHaveLength(1);
    expect(createdTrackers[0]).toBe(trackerBeforeNavigation);
    // This describe has no afterEach; later tests use real timers.
    vi.useRealTimers();
  });

  // #1286 D4: the page panel no longer collapses. A collapse stored before
  // that must not hide it, or the pages would be unreachable on a desktop.
  it("shows the page panel even when an old collapse is stored", () => {
    window.localStorage.setItem("hms.panel.open", "0");
    grantPharmacyPages();
    pathname.current = "/pharmacy";
    renderWithProviders(<HmsShell>content</HmsShell>);
    const panel = document.querySelector(".hms-page-panel")!;
    expect(panel.className).toContain("md:w-56");
    expect(panel.className).not.toContain("md:w-0");
    expect(document.documentElement.dataset.hmsPanel).toBeUndefined();
    expect(screen.queryByRole("button", { name: "Collapse page panel" })).toBeNull();
    window.localStorage.clear();
  });

  // #1255 spec D4: a zone with one page gets no page panel. The panel would
  // repeat the rail's one link, and its toggle would hide nothing.
  it("renders no page panel for a single-page zone", () => {
    seedCache(["pharmacy.dispense.read"]);
    pathname.current = "/dashboard";
    renderWithProviders(<HmsShell>content</HmsShell>);
    expect(screen.queryByRole("navigation", { name: "Dashboard" })).toBeNull();
    expect(screen.queryByRole("button", { name: /page panel/ })).toBeNull();
    expect(document.querySelector(".hms-page-panel")).toBeNull();
  });

  // Pages are counted after permission filtering: what the panel would list.
  it("keeps the page panel for a zone with several pages", () => {
    grantPharmacyPages();
    pathname.current = "/pharmacy";
    renderWithProviders(<HmsShell>content</HmsShell>);
    expect(screen.getByRole("navigation", { name: "PharmaConnect" })).toBeInTheDocument();
  });

  it("keeps the pharmacy panel in place while workspace kind loads", () => {
    grantPharmacyPages();
    pathname.current = "/pharmacy/dispense";
    workspaceContext.kind = null;
    workspaceContext.isLoading = true;
    function LoadingShell() {
      const [loaded, setLoaded] = useState(false);
      return (
        <HmsShell>
          <button
            disabled={loaded}
            onClick={() => {
              workspaceContext.kind = "pharmacy";
              workspaceContext.isLoading = false;
              setLoaded(true);
            }}
          >
            Finish loading workspace
          </button>
        </HmsShell>
      );
    }
    renderWithProviders(<LoadingShell />);
    const panel = screen.getByRole("navigation", { name: "PharmaConnect" });
    expect(panel.parentElement).toHaveClass("md:w-56");
    expect(within(panel).queryAllByRole("link")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Finish loading workspace" }));
    expect(screen.getByRole("navigation", { name: "PharmaConnect" }).parentElement).toHaveClass(
      "md:w-56",
    );
  });

  // #1258 D1: a heading per section, once, before its first permitted page.
  it("groups the page panel under section headings", () => {
    seedCache(["pharmacy.dispense.read", "pharmacy.stock.read", "pharmacy.catalogue.read"]);
    pathname.current = "/pharmacy";
    renderWithProviders(<HmsShell>content</HmsShell>);
    const panel = screen.getByRole("navigation", { name: "PharmaConnect" });
    const text = Array.from(panel.querySelectorAll("[data-section], a")).map(
      (node) => node.textContent,
    );
    expect(text).toEqual([
      "Overview",
      "Dispensing",
      "Past dispenses",
      "Inventory",
      "Low stock",
      "Stock across outlets",
      "Stock on hand",
      "Receiving",
      "Expiry & safety",
      "Product catalogue",
      "Catalogue proposals",
      "Recovery",
      "Retained stocktakes",
      "Staff",
      "Staff source",
    ]);
  });

  // Without the panel, the hospital name moves into the header so it is never
  // lost.
  it("names the tenant in the header when there is no page panel", async () => {
    pathname.current = "/dashboard";
    renderWithProviders(<HmsShell>content</HmsShell>);
    expect(await screen.findByTestId("tenant-name")).toHaveTextContent("Helivanta");
  });

  // #1286: the page panel has no header row, so the header names the tenant
  // on every page and the collapse control sits at the panel's foot.
  it("names the tenant in the header beside a page panel, which has no heading", async () => {
    grantPharmacyPages();
    pathname.current = "/pharmacy";
    renderWithProviders(<HmsShell>content</HmsShell>);
    expect(await screen.findByTestId("tenant-name")).toHaveTextContent("Helivanta");
    const panel = screen.getByRole("navigation", { name: "PharmaConnect" }).closest("aside")!;
    expect(within(panel).queryByRole("heading")).toBeNull();
    expect(within(panel).queryByRole("button")).toBeNull();
  });

  it("titles a denied payroll page without exposing its navigation link", () => {
    const permissions = ["patient.read", "lab.order.read"];
    seedCache(permissions);
    pathname.current = "/workforce/payroll-setup";
    renderWithProviders(
      <HmsShell>
        <p>You do not have access to payroll.</p>
      </HmsShell>,
    );

    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Payroll setup");
    const navigation = screen.getByRole("navigation", { name: "Staff" });
    expect(within(navigation).queryByRole("link", { name: "Payroll setup" })).toBeNull();
    expect(within(navigation).getByRole("link", { name: "Staff directory" })).not.toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByText("You do not have access to payroll.")).toBeInTheDocument();
  });

  it("titles a single-page zone by the zone", () => {
    pathname.current = "/dashboard";
    renderWithProviders(<HmsShell>content</HmsShell>);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Dashboard");
  });

  it("offers one Sign out, inside the account menu", async () => {
    pathname.current = "/dashboard";
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);
    expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
    await user.click(screen.getByRole("button", { name: /^Account/ }));
    const menu = screen.getByRole("dialog", { name: "Account" });
    expect(screen.getAllByRole("button", { name: "Sign out" })).toEqual([
      within(menu).getByRole("button", { name: "Sign out" }),
    ]);
  });

  it("names the signed-in person and their role at the hospital in the header", async () => {
    pathname.current = "/dashboard";
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/v1/iam/me/profile") {
          return new Response(
            JSON.stringify({
              subject: "doc",
              tenant_id: "tenant-a",
              display_name: "Asha Rao",
              email: "asha@example.test",
              roles: [{ key: "pharmacist", label: "Pharmacist" }],
            }),
          );
        }
        if (url === "/api/v1/workspace/branding") {
          return new Response(
            JSON.stringify({
              display_name: "Yes Hospital",
              welcome_text: "",
              logo_url: "",
              theme: "teal",
              login_layout: "centered",
            }),
          );
        }
        return new Response(JSON.stringify({ data: [] }));
      }),
    );
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);

    await user.click(await screen.findByRole("button", { name: "Account: Asha Rao" }));

    const menu = screen.getByRole("dialog", { name: "Account" });
    expect(
      await within(menu).findByRole("list", { name: "Role at Yes Hospital" }),
    ).toHaveTextContent("Pharmacist");
  });

  // Light only (#1255 spec D1).
  it("has no theme toggle", () => {
    pathname.current = "/dashboard";
    renderWithProviders(<HmsShell>content</HmsShell>);
    expect(screen.queryByRole("button", { name: /theme/i })).toBeNull();
  });
});

// #1270: the rail reads in one grouped order, shows nothing partial while
// permissions load, and keeps its collapse control out of the zone list.
describe("zone rail", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });
  afterEach(() => vi.unstubAllGlobals());

  const everyZone = [
    "patient.read",
    "medicore.visit.read",
    "lab.order.read",
    "pharmacy.dispense.read",
    "supply.directory.read",
    "emergency.base.read",
    "workspace.branding.manage",
  ];

  function grant(permissions: string[]) {
    seedCache(permissions);
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({ data: permissions, subject: "doc", tenant_id: "tenant-a" }),
      }),
    );
  }

  it("lists zones in one grouped order with Settings at the foot", () => {
    grant(everyZone);
    pathname.current = "/dashboard";
    renderWithProviders(<HmsShell>content</HmsShell>);

    const zones = screen.getByRole("navigation", { name: "Zones" });
    const labels = Array.from(zones.querySelectorAll("a")).map((a) => a.getAttribute("aria-label"));
    expect(labels).toEqual([
      "Dashboard",
      "Patients",
      "MediCore",
      "Lab",
      "Pharmacy (PharmaConnect)",
      "EmergencyConnect",
      "Supply Connect",
      "Staff",
    ]);
    const settings = screen.getByRole("link", { name: "Settings" });
    expect(zones).not.toContainElement(settings);
    expect(zones.compareDocumentPosition(settings) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  // #1286 D2: the short label is visible text; the link keeps the full name,
  // after the words it shows (#1369).
  it("labels each collapsed rail icon with its short name", () => {
    grant(everyZone);
    pathname.current = "/dashboard";
    renderWithProviders(<HmsShell>content</HmsShell>);

    const pharmacy = screen.getByRole("link", { name: "Pharmacy (PharmaConnect)" });
    expect(pharmacy).toHaveTextContent("Pharmacy");
    expect(screen.getByRole("link", { name: "EmergencyConnect" })).toHaveTextContent("Emergency");
  });

  // #1296: one active marker, the pill, as on the page panel.
  it("marks the active zone with its pill alone", () => {
    grant(everyZone);
    pathname.current = "/pharmacy";
    renderWithProviders(<HmsShell>content</HmsShell>);
    const active = screen.getByRole("link", { name: "Pharmacy (PharmaConnect)" });
    expect(active).toHaveAttribute("aria-current", "page");
    expect(active.querySelector("span[aria-hidden='true']")).toBeNull();
  });

  it("shows placeholders, not a partial list, while permissions load", () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockImplementation((url: string) =>
          String(url).includes("/iam/me/permissions")
            ? new Promise(() => {})
            : Promise.resolve({ ok: true, status: 200, json: async () => ({}) }),
        ),
    );
    pathname.current = "/patients";
    renderWithProviders(<HmsShell>content</HmsShell>);

    const zones = screen.getByRole("navigation", { name: "Zones", hidden: true });
    expect(zones).toHaveAttribute("aria-busy", "true");
    expect(zones.querySelectorAll("a")).toHaveLength(0);
    expect(screen.queryByRole("link", { name: "Settings" })).not.toBeInTheDocument();
    expect(screen.getAllByTestId("nav-placeholder").length).toBeGreaterThan(0);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Patients");
  });

  it("keeps the collapse control icon-only, outside the zone list", () => {
    grant(everyZone);
    pathname.current = "/dashboard";
    renderWithProviders(<HmsShell>content</HmsShell>);

    // Either state: an earlier test's unwritable-storage flag is module state.
    const toggle = screen.getByRole("button", { name: /^(Expand|Collapse) navigation$/ });
    expect(screen.getByRole("navigation", { name: "Zones" })).not.toContainElement(toggle);
    expect(toggle).toHaveTextContent("");
    fireEvent.click(toggle);
    expect(toggle).toHaveTextContent("");
    const settings = screen.getByRole("link", { name: "Settings" });
    expect(
      settings.compareDocumentPosition(toggle) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });
});

// #1299: on a phone the rail and page panel live behind one header button.
describe("phone menu", () => {
  beforeEach(() => {
    window.localStorage.clear();
    pathname.current = "/pharmacy";
  });
  afterEach(() => vi.unstubAllGlobals());

  it("lists the zones and the current zone's pages, marking the current ones", async () => {
    grantPharmacyPages();
    // The queue's address since #576 moved the overview to /pharmacy.
    pathname.current = "/pharmacy/dispense";
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);
    const open = screen.getByRole("button", { name: "Open menu" });
    expect(open).toHaveAttribute("aria-expanded", "false");
    await user.click(open);
    expect(open).toHaveAttribute("aria-expanded", "true");
    const menu = screen.getByRole("dialog", { name: "Menu" });
    expect(within(menu).getByRole("link", { name: "Dashboard" })).toBeVisible();
    expect(within(menu).getByRole("link", { name: "PharmaConnect" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(within(menu).getByRole("link", { name: "Past dispenses" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(within(menu).getByText("Inventory")).toBeVisible();
    expect(within(menu).getByRole("link", { name: "Stock on hand" })).toBeVisible();
    expect(within(menu).getByRole("button", { name: "Close menu" })).toHaveFocus();
  });

  it("closes on Escape and returns focus to the menu button", async () => {
    grantPharmacyPages();
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog", { name: "Menu" })).toBeNull();
    expect(screen.getByRole("button", { name: "Open menu" })).toHaveFocus();
  });

  it("closes once a page is chosen", async () => {
    grantPharmacyPages();
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    await user.click(
      within(screen.getByRole("dialog", { name: "Menu" })).getByRole("link", {
        name: "Stock on hand",
      }),
    );
    expect(screen.queryByRole("dialog", { name: "Menu" })).toBeNull();
  });

  it("shows placeholders, not a partial list, while permissions load", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => new Promise(() => {})),
    );
    const { user } = renderWithProviders(<HmsShell>content</HmsShell>);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    const menu = screen.getByRole("dialog", { name: "Menu" });
    expect(within(menu).queryAllByRole("link")).toHaveLength(0);
    expect(within(menu).getAllByTestId("nav-placeholder").length).toBeGreaterThan(0);
  });
});

// #1836: the chrome is flat. The rail is a full-height ink column whose current
// zone carries a fixed marker, never the tenant accent, which is not
// guaranteed to show on ink.
describe("flat chrome (#1836)", () => {
  const permissions = ["pharmacy.dispense.read", "pharmacy.stock.read"];

  // Signed-in shell with this tenant's branding, at `path`. Resolves once the
  // branding has loaded, so assertions see the tenant's values, not defaults.
  async function renderShell(
    overrides: Partial<Branding> = {},
    path = "/dashboard",
  ): Promise<ReturnType<typeof renderWithProviders>> {
    const branding = { ...DEFAULT_BRANDING, display_name: "YES HOSPITAL", ...overrides };
    seedCache(permissions);
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) =>
        url === "/api/v1/workspace/branding"
          ? new Response(JSON.stringify(branding))
          : new Response(
              JSON.stringify({ data: permissions, subject: "doc", tenant_id: "tenant-a" }),
            ),
      ),
    );
    pathname.current = path;
    const rendered = renderWithProviders(<HmsShell>content</HmsShell>);
    await waitFor(() =>
      expect(screen.getByTestId("tenant-name")).toHaveTextContent(branding.display_name),
    );
    return rendered;
  }

  afterEach(() => {
    vi.unstubAllGlobals();
    window.localStorage.clear();
  });

  it("draws the rail flat and full height from md", async () => {
    await renderShell();
    const rail = document.querySelector("aside.hms-rail")!;
    for (const card of ["md:m-2", "md:rounded-xl", "md:shadow-sm", "md:self-start", "md:border"])
      expect(rail.className.split(/\s+/)).not.toContain(card);
    expect(rail.className.split(/\s+/)).toContain("md:h-full");
  });

  it("marks the current zone with the fixed rail marker, never the tenant accent", async () => {
    await renderShell({ theme: "indigo" }, "/pharmacy");
    const current = screen
      .getByRole("navigation", { name: "Zones" })
      .querySelector('[aria-current="page"]')!;
    expect(current.className).toContain("hms-current");
    expect(current.className).not.toMatch(/hms-accent/);
  });

  it("marks the current zone the same way in the phone menu", async () => {
    const { user } = await renderShell({ theme: "indigo" }, "/pharmacy");
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    const current = within(screen.getByRole("dialog", { name: "Menu" }))
      .getAllByRole("link")
      .find(
        (link) =>
          link.getAttribute("aria-current") === "page" &&
          /PharmaConnect/.test(link.textContent ?? ""),
      )!;
    expect(current.className).toContain("hms-current");
    expect(current.className).not.toMatch(/hms-accent/);
  });

  it("puts the platform mark alone in the rail head", async () => {
    await renderShell({ logo_url: "https://example.test/logo.png" });
    const home = screen.getByRole("link", { name: "Helivanta home" });
    expect(within(home).queryByRole("img")).toBeNull();
    // The Helivanta mark, white on ink with the on-ink pulse (#1835 D6).
    expect(home.querySelector("svg path")!.getAttribute("stroke")).toBe("var(--hms-accent-on-ink)");
    expect(home.querySelector(".lucide-heart-pulse")).toBeNull();
  });

  it("draws the header as a row and the page panel as a column", async () => {
    // A page these permissions reach, so the panel has a current page.
    await renderShell({}, "/pharmacy/stock");
    const header = screen.getByRole("banner");
    const headerClasses = header.className.split(/\s+/);
    for (const card of ["md:rounded-xl", "md:shadow-sm", "md:border"])
      expect(headerClasses).not.toContain(card);
    expect(headerClasses).toContain("border-b");
    const panel = document.querySelector(".hms-page-panel")!;
    expect(panel.className).not.toMatch(/md:rounded-xl|md:shadow-sm|md:self-start|sidebar/);
    expect(panel.className).toContain("md:w-56");
    const current = within(panel as HTMLElement)
      .getAllByRole("link")
      .find((link) => link.getAttribute("aria-current") === "page")!;
    expect(current.className).toContain("hms-page-current");
    expect(current.className).not.toMatch(/sidebar/);
  });

  it("shows the tenant logo in the header only when one is set", async () => {
    const first = await renderShell({ logo_url: "" });
    expect(within(screen.getByRole("banner")).queryByRole("img")).toBeNull();
    first.unmount();
    await renderShell({ logo_url: "https://example.test/logo.png" });
    const logo = within(screen.getByRole("banner")).getByRole("img", { name: "YES HOSPITAL logo" });
    fireEvent.error(logo);
    expect(within(screen.getByRole("banner")).queryByRole("img")).toBeNull();
  });

  it("keeps a long hospital name from pushing the account menu off the row", async () => {
    await renderShell({ display_name: "H".repeat(100), logo_url: "https://example.test/logo.png" });
    expect(screen.getByRole("banner").firstElementChild!.className.split(/\s+/)).toContain(
      "flex-wrap",
    );
    // The name gives way, never the page title: the left group and the name can
    // shrink, the title cannot (#1836 review).
    const name = screen.getByTestId("tenant-name");
    expect(name.className.split(/\s+/)).toContain("min-w-0");
    expect(name.parentElement!.className.split(/\s+/)).toContain("min-w-0");
    expect(screen.getByRole("heading", { level: 1 }).className.split(/\s+/)).toContain("shrink-0");
  });

  it("rings the rail's controls in the rail focus colour", async () => {
    await renderShell({ theme: "indigo" });
    const collapse = screen.getByRole("button", { name: /(Expand|Collapse) navigation/ });
    expect(collapse.className).toContain("focus-visible:ring-(--sidebar-ring)");
    expect(collapse.className).not.toMatch(/hms-accent/);
    const rail = screen.getByRole("navigation", { name: "Zones" });
    for (const link of within(rail).getAllByRole("link"))
      expect(link.className).toContain("focus-visible:ring-(--sidebar-ring)");
  });

  it("rings the phone menu's controls in the rail focus colour", async () => {
    await renderShell({ theme: "indigo" }, "/pharmacy/stock");
    fireEvent.click(screen.getByRole("button", { name: "Open menu" }));
    const menu = screen.getByRole("navigation", { name: "Menu" });
    const controls = [
      ...within(menu).getAllByRole("link"),
      screen.getByRole("button", { name: "Close menu" }),
    ];
    expect(controls.length).toBeGreaterThan(2);
    for (const control of controls)
      expect(control.className).toContain("focus-visible:ring-(--sidebar-ring)");
  });
});
