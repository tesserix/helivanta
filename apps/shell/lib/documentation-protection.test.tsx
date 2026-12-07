import { beforeEach, expect, it, vi } from "vitest";
import { readFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import manifest from "../content/docs/downloads/manifest.json";
import { documentationDownload } from "./documentation-download";
import Home from "../app/(workspace)/docs/page";
import Module from "../app/(workspace)/docs/[module]/page";
import Article from "../app/(workspace)/docs/[module]/[article]/page";
import Cases from "../app/(workspace)/docs/[module]/tests/page";
import Case from "../app/(workspace)/docs/[module]/tests/[caseId]/page";
import Downloads from "../app/(workspace)/docs/[module]/downloads/page";
import Search from "../app/(workspace)/docs/search/page";
import Glossary from "../app/(workspace)/docs/glossary/page";
import Layout from "../app/(workspace)/docs/layout";

const identity = vi.hoisted(() => ({ cookie: "signed-session", status: 200 }));
vi.mock("server-only", () => ({}));
vi.mock("node:fs/promises", async (original) => {
  const actual = await original<typeof import("node:fs/promises")>();
  return { ...actual, readFile: vi.fn(actual.readFile) };
});
vi.mock("next/headers", () => ({
  cookies: async () => ({ get: () => (identity.cookie ? { value: identity.cookie } : undefined) }),
}));
vi.mock("next/navigation", () => ({
  redirect: (location: string) => {
    throw new Error(`redirect:${location}`);
  },
  notFound: () => {
    throw new Error("not_found");
  },
}));
const pages = [
  () => Home(),
  () => Module({ params: Promise.resolve({ module: "pharmacy" }) }),
  () => Article({ params: Promise.resolve({ module: "pharmacy", article: "stock" }) }),
  () => Cases({ params: Promise.resolve({ module: "pharmacy" }) }),
  () => Case({ params: Promise.resolve({ module: "pharmacy", caseId: "PH-COUNT-08" }) }),
  () => Downloads({ params: Promise.resolve({ module: "pharmacy" }) }),
  () => Search(),
  () => Glossary(),
  () => Layout({ children: "protected" }),
];
beforeEach(() => {
  identity.cookie = "signed-session";
  identity.status = 200;
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      Response.json(
        { subject: "reader", tenant_id: "550e8400-e29b-41d4-a716-446655440000", data: [] },
        { status: identity.status },
      ),
    ),
  );
});
it.each([401, 403, 503])(
  "refuses every document entry point and search props when IAM returns %s",
  async (status) => {
    identity.status = status;
    for (const page of pages)
      await expect(page()).rejects.toThrow(
        status === 503 ? "documentation_identity_unavailable" : "redirect:/login",
      );
    const response = await documentationDownload("pharmacy-guide.pdf");
    expect(response.status).toBe(status === 503 ? 503 : 401);
    expect(response.headers.get("cache-control")).toContain("no-store");
    expect(await response.text()).not.toContain("%PDF");
  },
);
it("rejects a missing cookie before contacting IAM or reading a document", async () => {
  identity.cookie = "";
  for (const page of pages) await expect(page()).rejects.toThrow("redirect:/login");
  expect((await documentationDownload("pharmacy-guide.pdf")).status).toBe(401);
  expect(fetch).not.toHaveBeenCalled();
});
it.each(["pharmacy-guide.pdf", "pharmacy-results.csv"])(
  "releases only the complete versioned %s after server verification",
  async (file) => {
    const response = await documentationDownload(file);
    const bytes = new Uint8Array(await response.arrayBuffer());
    const entry = manifest.files[file as keyof typeof manifest.files];
    expect(response.status).toBe(200);
    expect(response.headers.get("content-disposition")).toBe(`attachment; filename="${file}"`);
    expect(response.headers.get("cache-control")).toContain("private, no-store");
    expect(response.headers.get("x-robots-tag")).toBe("noindex, nofollow");
    expect(bytes.length).toBe(entry.bytes);
    expect(createHash("sha256").update(bytes).digest("hex")).toBe(entry.sha256);
  },
);
it.each(["../../package.json", "manifest.json", "toString", "PHARMACY-GUIDE.PDF"])(
  "refuses unregistered file %s",
  async (file) => {
    expect((await documentationDownload(file)).status).toBe(404);
  },
);
it("returns not-found for unknown modules, articles and cases only after authentication", async () => {
  await expect(Module({ params: Promise.resolve({ module: "private" }) })).rejects.toThrow(
    "not_found",
  );
  await expect(
    Article({ params: Promise.resolve({ module: "pharmacy", article: "runbook" }) }),
  ).rejects.toThrow("not_found");
  await expect(
    Case({ params: Promise.resolve({ module: "pharmacy", caseId: "unknown" }) }),
  ).rejects.toThrow("not_found");
});

it("does not release a corrupt or unavailable artifact", async () => {
  vi.mocked(readFile).mockResolvedValueOnce(Buffer.from("incomplete"));
  expect((await documentationDownload("pharmacy-guide.pdf")).status).toBe(503);
  vi.mocked(readFile).mockRejectedValueOnce(new Error("missing file"));
  const response = await documentationDownload("pharmacy-results.csv");
  expect(response.status).toBe(503);
  expect(await response.text()).not.toContain("missing file");
});
