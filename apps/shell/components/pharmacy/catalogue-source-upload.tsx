"use client";

import "@/lib/csp-zod";
import { useEffect, useMemo, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  capabilityForPanel,
  pharmacyKey,
  usePermissions,
  useReleaseCapabilities,
  type PharmacyCatalogueSourceInput,
  type PharmacyCatalogueSourceScope,
} from "@helivanta/api";
import { Field, Panel, RefreshButton, RequestFailure, SelectControl } from "@helivanta/ui";
import { Button, Input } from "@tesserix/web";
import { useCatalogueSourceUpload } from "./use-catalogue-source-upload";

export function CatalogueSourceUploadPanel({
  scope,
  writable,
}: {
  scope: PharmacyCatalogueSourceScope;
  writable: boolean;
}) {
  const permission = usePermissions();
  const release = useReleaseCapabilities();
  if (
    !writable ||
    permission.isLoading ||
    permission.tenantId?.toLowerCase() !== scope.tenantId.toLowerCase() ||
    permission.subject !== scope.subject ||
    !permission.can("pharmacy.catalogue.write") ||
    !permission.can("pharmacy.catalogue.read") ||
    release.isLoading ||
    release.isTransitioning
  )
    return null;
  if (release.error)
    return (
      <RequestFailure
        message="Source upload availability could not be checked."
        error={release.error}
        retry={release.refresh}
      />
    );
  if (
    !release.available("pharmacy_catalogue") ||
    !release.available(capabilityForPanel("pharmacy.catalogue_source_upload"))
  )
    return null;
  return (
    <SourceUpload
      key={JSON.stringify([
        scope.tenantId.toLowerCase(),
        scope.subject,
        scope.pharmacyId.toLowerCase(),
        scope.outletId.toLowerCase(),
      ])}
      scope={scope}
    />
  );
}
function SourceUpload({ scope }: { scope: PharmacyCatalogueSourceScope }) {
  const command = useCatalogueSourceUpload(scope);
  const [file, setFile] = useState<File | null>(null);
  const [fileInputKey, setFileInputKey] = useState(0);
  const [format, setFormat] = useState<PharmacyCatalogueSourceInput["content_type"] | "">("");
  const cache = useQueryClient();
  const { tenantId, subject, pharmacyId, outletId } = scope;
  const historyKey = useMemo(
    () => pharmacyKey({ tenantId, pharmacyId, outletId }, "catalogue", "source-history", subject),
    [tenantId, subject, pharmacyId, outletId],
  );
  useEffect(() => {
    if (command.source) void cache.invalidateQueries({ queryKey: historyKey, exact: true });
  }, [command.source, historyKey, cache]);
  const done = command.source && command.source.source_status !== "upload_pending";
  const canChoose = !command.busy && !command.blocked;
  const canSend = canChoose && file !== null && format !== "";
  return (
    <Panel aria-label="Prepare catalogue source" className="space-y-4">
      <h3 className="font-semibold">Prepare catalogue source</h3>
      <p className="text-sm text-muted-foreground">
        Choose an original CSV or XLSX file up to 5 MiB. Preparation records its exact identity
        before a separate upload. This does not approve medicines or change stock.
      </p>
      {command.busy && (
        <p role="status" className="text-sm">
          Source operation in progress. Keep this tab open.
        </p>
      )}
      {command.notice && (
        <p role="alert" className="text-sm">
          {command.notice}
        </p>
      )}
      {command.source && (
        <p role="status" className="text-sm">
          {command.source.filename}:{" "}
          {command.source.source_status === "upload_pending"
            ? "Original file upload required"
            : command.source.source_status === "scan_pending"
              ? "Received; scan pending"
              : command.source.source_status === "available"
                ? "Ready for preview"
                : command.source.source_status === "rejected"
                  ? "Source rejected"
                  : "Scan unavailable"}
          .
        </p>
      )}
      {!done && (
        <>
          {command.reference && (
            <p className="text-sm text-muted-foreground">
              An original source reference is retained for this account and outlet. Check its status
              first. To continue, choose the exact original file and format. A changed file cannot
              replace it.
            </p>
          )}
          <Field id="catalogue-source-file" label="Original source file">
            <Input
              key={fileInputKey}
              id="catalogue-source-file"
              type="file"
              accept=".csv,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
              disabled={!canChoose}
              onChange={(event) => setFile(event.target.files?.[0] ?? null)}
            />
          </Field>
          <Field id="catalogue-source-format" label="Source format">
            <SelectControl
              id="catalogue-source-format"
              value={format || undefined}
              placeholder="Choose the original format"
              disabled={!canChoose}
              onValueChange={(value) => {
                if (
                  value === "text/csv" ||
                  value === "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                )
                  setFormat(value);
              }}
              options={[
                { value: "text/csv", label: "CSV" },
                {
                  value: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
                  label: "XLSX",
                },
              ]}
            />
          </Field>
          <div className="flex flex-wrap gap-3">
            {command.source?.source_status !== "upload_pending" && (
              <Button
                type="button"
                disabled={!canSend}
                onClick={() => {
                  if (file && format) void command.prepare(file, format);
                }}
              >
                {command.reference ? "Resume original preparation" : "Prepare source"}
              </Button>
            )}
            {command.source?.source_status === "upload_pending" && (
              <Button
                type="button"
                disabled={!canSend}
                onClick={() => {
                  if (file && format) void command.upload(file, format);
                }}
              >
                Upload original file
              </Button>
            )}
            {command.reference && (
              <RefreshButton
                refresh={command.recover}
                error={command.error}
                busy={command.busy || command.blocked}
              >
                Check original source
              </RefreshButton>
            )}
          </div>
        </>
      )}
      {done && (
        <div className="space-y-3">
          <p className="text-sm text-muted-foreground">
            Use import history to inspect the latest scan result. Mapping and medicine review remain
            separate steps.
          </p>
          <Button
            type="button"
            variant="outline"
            disabled={command.busy}
            onClick={() => {
              command.startAnother();
              setFile(null);
              setFormat("");
              setFileInputKey((value) => value + 1);
            }}
          >
            Prepare another source
          </Button>
        </div>
      )}
    </Panel>
  );
}
