import { afterEach, expect, it, vi } from "vitest";

import { markSetupResume, peekSetupResume, takeSetupResume } from "./setup-resume";

afterEach(() => {
  vi.restoreAllMocks();
  window.sessionStorage.clear();
});

// #1937 D2: the note records which setup journey wrote it.
it.each(["signup", "staff"] as const)("round-trips the %s journey", (journey) => {
  markSetupResume(journey);
  expect(peekSetupResume()).toBe(journey);
  expect(peekSetupResume()).toBe(journey);
  expect(takeSetupResume()).toBe(journey);
  expect(peekSetupResume()).toBeNull();
  expect(takeSetupResume()).toBeNull();
});

it("treats an unknown value as no note, and consumes it", () => {
  window.sessionStorage.setItem("helivanta.setupResume", "admin");
  expect(peekSetupResume()).toBeNull();
  expect(takeSetupResume()).toBeNull();
  expect(window.sessionStorage.getItem("helivanta.setupResume")).toBeNull();
});

it("falls back to no note when storage is refused", () => {
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new DOMException("denied", "SecurityError");
  });
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw new DOMException("denied", "SecurityError");
  });
  expect(() => markSetupResume("signup")).not.toThrow();
  expect(peekSetupResume()).toBeNull();
  expect(takeSetupResume()).toBeNull();
});
