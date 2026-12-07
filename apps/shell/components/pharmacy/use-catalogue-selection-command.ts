"use client";

import "@/lib/csp-zod";

import { useEffect, useRef, useState } from "react";
import { z } from "zod";
import {
  ApiError,
  createPharmacyCatalogueSelectionRecovery,
  newPharmacyId,
  pharmacyCatalogueSelectionRecoverySchema,
  pharmacyKey,
  preparePharmacyCatalogueSelectionInput,
  readPharmacyCatalogueLatestPreview,
  readPharmacyCatalogueSource,
  recordPharmacyCatalogueSelection,
  recoverPharmacyCatalogueSelection,
  retryPharmacyCatalogueSelection,
  onTenantTransition,
  type PharmacyCataloguePreview,
  type PharmacyCatalogueSelection,
  type PharmacyCatalogueSelectionInput,
  type PharmacyCatalogueSelectionRecovery,
  type PharmacyCatalogueSelectionScope,
} from "@helivanta/api";

type Preview = Pick<
  PharmacyCataloguePreview,
  | "id"
  | "batch_id"
  | "file_id"
  | "actor_subject"
  | "preview_version"
  | "source_version"
  | "source_sha256"
>;
const refusedSchema = z
  .object({
    version: z.literal(1),
    state: z.literal("refused"),
    reference: pharmacyCatalogueSelectionRecoverySchema,
  })
  .strict();
const storedSchema = z.union([pharmacyCatalogueSelectionRecoverySchema, refusedSchema]);

function initial(key: string) {
  try {
    const raw = window.sessionStorage.getItem(key);
    if (raw === null) return { raw, reference: null, refused: false, blocked: false };
    const parsed = storedSchema.parse(JSON.parse(raw));
    return {
      raw,
      reference: "reference" in parsed ? parsed.reference : parsed,
      refused: "reference" in parsed,
      blocked: false,
    };
  } catch {
    return { raw: null, reference: null, refused: false, blocked: true };
  }
}

export function useCatalogueSelectionCommand(
  scope: PharmacyCatalogueSelectionScope,
  preview: Preview,
) {
  const key = JSON.stringify(
    pharmacyKey(
      scope,
      "catalogue",
      "selection-command",
      scope.subject,
      scope.batchId.toLowerCase(),
      scope.previewId.toLowerCase(),
      scope.rowId.toLowerCase(),
    ),
  );
  const [first] = useState(() => initial(key));
  const [mountedKey] = useState(key);
  const bound =
    mountedKey === key &&
    preview.id.toLowerCase() === scope.previewId.toLowerCase() &&
    preview.batch_id.toLowerCase() === scope.batchId.toLowerCase() &&
    preview.actor_subject === scope.subject;
  const blocked = first.blocked || !bound;
  const [reference, setReference] = useState<PharmacyCatalogueSelectionRecovery | null>(
    first.reference,
  );
  const [refused, setRefused] = useState(first.refused);
  const [busy, setBusy] = useState(false);
  const [receipt, setReceipt] = useState<PharmacyCatalogueSelection>();
  const [notice, setNotice] = useState<string | null>(
    first.blocked
      ? "The original proposal reference cannot be read. Restore recovery access before choosing again."
      : null,
  );
  const retained = useRef<PharmacyCatalogueSelectionRecovery | null>(first.reference);
  const refusedRef = useRef(first.refused);
  const accepted = useRef<PharmacyCatalogueSelection | undefined>(undefined);
  const stored = useRef(first.raw);
  const inFlight = useRef(false);
  const active = useRef(true);
  const controller = useRef(new AbortController());

  useEffect(() => {
    active.current = true;
    if (controller.current.signal.aborted) controller.current = new AbortController();
    const unsubscribe = onTenantTransition(() => {
      controller.current.abort();
      controller.current = new AbortController();
    });
    return () => {
      active.current = false;
      controller.current.abort();
      unsubscribe();
    };
  }, [key]);

  function retain(value: PharmacyCatalogueSelectionRecovery, isRefused = false) {
    if (sessionStorage.getItem(key) !== stored.current)
      throw new Error("Original proposal reference changed");
    const raw = JSON.stringify(
      isRefused ? { version: 1, state: "refused", reference: value } : value,
    );
    sessionStorage.setItem(key, raw);
    if (sessionStorage.getItem(key) !== raw)
      throw new Error("Original proposal reference was not retained");
    stored.current = raw;
    retained.current = value;
    refusedRef.current = isRefused;
    setReference(value);
    setRefused(isRefused);
  }
  function clear() {
    if (sessionStorage.getItem(key) !== stored.current)
      throw new Error("Original proposal reference changed");
    sessionStorage.removeItem(key);
    if (sessionStorage.getItem(key) !== null)
      throw new Error("Original proposal reference was not cleared");
    stored.current = null;
    retained.current = null;
    refusedRef.current = false;
    setReference(null);
    setRefused(false);
  }
  function accept(value: PharmacyCatalogueSelection) {
    clear();
    accepted.current = value;
    setReceipt(value);
    setNotice("Proposal recorded. Review and import are still required.");
  }
  async function run(
    kind: "stage" | "recover" | "reset",
    action: (signal: AbortSignal) => Promise<void>,
  ) {
    if (inFlight.current || blocked) return;
    inFlight.current = true;
    const signal = controller.current.signal;
    setBusy(true);
    setNotice(null);
    try {
      await action(signal);
    } catch (error) {
      if (!active.current || signal.aborted) return;
      if (
        kind === "stage" &&
        retained.current &&
        error instanceof ApiError &&
        error.status === 409 &&
        error.code === "catalogue_import_conflict"
      ) {
        try {
          retain(retained.current, true);
        } catch {
          /* Keep the existing reference held. */
        }
        setNotice(
          "Proposal refused. Refresh the current preview and source before choosing again.",
        );
      } else if (kind === "reset") {
        setNotice(
          "The current source and preview could not be verified. Refresh before choosing again.",
        );
      } else {
        setNotice(
          retained.current
            ? "The original proposal could not be confirmed. Check its result or retry the original proposal with the same reason."
            : "The proposal could not be prepared or retained. Check the reason and recovery access before choosing again.",
        );
      }
    } finally {
      inFlight.current = false;
      if (active.current) setBusy(false);
    }
  }

  function stage(input: PharmacyCatalogueSelectionInput) {
    return run("stage", async (signal) => {
      if (accepted.current) return;
      if (refusedRef.current) throw new Error("Refresh refused proposal first");
      const prepared = preparePharmacyCatalogueSelectionInput(input);
      let original = retained.current;
      const retry = original !== null;
      if (!original) {
        original = await createPharmacyCatalogueSelectionRecovery(scope, newPharmacyId(), prepared);
        if (!active.current || signal.aborted) return;
        retain(original);
      }
      const value = retry
        ? await retryPharmacyCatalogueSelection(scope, original, prepared, signal)
        : await recordPharmacyCatalogueSelection(scope, original.command_id, prepared, signal);
      if (!active.current || signal.aborted) return;
      accept(value);
    });
  }
  function recover() {
    return run("recover", async (signal) => {
      const original = retained.current;
      if (!original) return;
      const value = await recoverPharmacyCatalogueSelection(scope, original, signal);
      if (!active.current || signal.aborted) return;
      accept(value);
    });
  }
  function resetRefused() {
    return run("reset", async (signal) => {
      if (!retained.current || !refusedRef.current) return;
      const [head, source] = await Promise.all([
        readPharmacyCatalogueLatestPreview(scope, scope.batchId, signal),
        readPharmacyCatalogueSource(scope, scope.batchId, signal),
      ]);
      if (!active.current || signal.aborted) return;
      const current = head.preview;
      if (
        !current ||
        current.id.toLowerCase() !== scope.previewId.toLowerCase() ||
        current.preview_version !== preview.preview_version ||
        current.source_version !== preview.source_version ||
        current.source_sha256 !== preview.source_sha256 ||
        current.file_id.toLowerCase() !== preview.file_id.toLowerCase() ||
        current.actor_subject !== scope.subject ||
        source.source_status !== "available" ||
        source.source_version !== preview.source_version ||
        source.sha256 !== preview.source_sha256 ||
        source.file_id.toLowerCase() !== preview.file_id.toLowerCase()
      ) {
        throw new Error("Current preview or source changed");
      }
      clear();
      setNotice("Current source and preview refreshed. Choose a candidate for a new proposal.");
    });
  }
  return {
    reference: bound ? reference : null,
    refused: bound && refused,
    busy,
    receipt: bound ? receipt : undefined,
    notice: bound
      ? notice
      : "The original row preview could not be verified. Refresh before choosing a candidate.",
    blocked,
    stage,
    recover,
    resetRefused,
  };
}
