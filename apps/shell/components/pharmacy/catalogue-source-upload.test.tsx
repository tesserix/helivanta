import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, expect, it, vi } from "vitest";
import { CatalogueSourceUploadPanel } from "./catalogue-source-upload";
const controls = vi.hoisted(() => ({
  allowed: true,
  enabled: true,
  prepare: vi.fn(),
  upload: vi.fn(),
  recover: vi.fn(),
}));
const scope = {
  tenantId: "0199e000-0000-7000-8000-000000000001",
  pharmacyId: "0199e000-0000-7000-8000-000000000002",
  outletId: "0199e000-0000-7000-8000-000000000003",
  subject: "TEST-uploader",
};
vi.mock("@helivanta/api", async (original) => ({
  ...(await original<typeof import("@helivanta/api")>()),
  usePermissions: () => ({
    tenantId: scope.tenantId,
    subject: scope.subject,
    isLoading: false,
    can: () => controls.allowed,
  }),
  useReleaseCapabilities: () => ({
    isLoading: false,
    isTransitioning: false,
    error: null,
    available: () => controls.enabled,
  }),
}));
vi.mock("./use-catalogue-source-upload", () => ({
  useCatalogueSourceUpload: () => ({
    reference: null,
    source: null,
    notice: null,
    busy: false,
    blocked: false,
    error: null,
    prepare: controls.prepare,
    upload: controls.upload,
    recover: controls.recover,
  }),
}));
function mount(writable = true) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <CatalogueSourceUploadPanel scope={scope} writable={writable} />
    </QueryClientProvider>,
  );
}
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  controls.allowed = true;
  controls.enabled = true;
});
it("requires a file and explicit format and prepares without automatically uploading bytes", async () => {
  mount();
  expect(screen.getByRole("button", { name: "Prepare source" })).toBeDisabled();
  const file = new File(["code,name"], "TEST source.csv", { type: "text/csv" });
  await userEvent.upload(screen.getByLabelText("Original source file"), file);
  expect(screen.getByRole("button", { name: "Prepare source" })).toBeDisabled();
  await userEvent.click(screen.getByRole("combobox", { name: "Source format" }));
  await userEvent.click(await screen.findByRole("option", { name: "CSV" }));
  await userEvent.click(screen.getByRole("button", { name: "Prepare source" }));
  expect(controls.prepare).toHaveBeenCalledWith(file, "text/csv");
  expect(controls.upload).not.toHaveBeenCalled();
  expect(screen.getByText(/does not approve medicines or change stock/)).toBeVisible();
});
it.each(["permission", "release", "writable"])(
  "withholds source writes when %s is unavailable",
  (mode) => {
    if (mode === "permission") controls.allowed = false;
    if (mode === "release") controls.enabled = false;
    const view = mount(mode !== "writable");
    expect(view.container.textContent).toBe("");
  },
);
