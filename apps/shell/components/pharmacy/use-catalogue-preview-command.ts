"use client";

import "@/lib/csp-zod";

import { z } from "zod";
import { useMutation } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import {
  ApiError,
  createPharmacyCataloguePreviewRecovery,
  readPharmacyCatalogueSource,
  newPharmacyId,
  onTenantTransition,
  tenantTransitionPending,
  pharmacyCataloguePreviewRecoverySchema,
  pharmacyKey,
  recordPharmacyCataloguePreview,
  recoverPharmacyCataloguePreview,
  verifyPharmacyCataloguePreviewRecoveryInput,
  type PharmacyCataloguePreview,
  type PharmacyCataloguePreviewInput,
  type PharmacyCataloguePreviewRecovery,
  type PharmacyCataloguePreviewScope,
  type PharmacyCataloguePreviewSource,
} from "@helivanta/api";

const retainedPreviewSchema = z.union([
  pharmacyCataloguePreviewRecoverySchema,
  z
    .object({
      version: z.literal(1),
      state: z.literal("refused"),
      reference: pharmacyCataloguePreviewRecoverySchema,
    })
    .strict(),
]);

export function useCataloguePreviewCommand(
  scope: PharmacyCataloguePreviewScope,
  source: PharmacyCataloguePreviewSource,
) {
  const storageKey = JSON.stringify(
    pharmacyKey(scope, "catalogue-preview-recovery", scope.subject, source.id),
  );
  const [initial] = useState(() => {
    try {
      const raw = sessionStorage.getItem(storageKey);
      const retained = raw !== null ? retainedPreviewSchema.parse(JSON.parse(raw)) : null;
      const refused = retained !== null && "state" in retained;
      const reference = retained && ("state" in retained ? retained.reference : retained);
      if (reference && reference.batch_id.toLowerCase() !== source.id.toLowerCase())
        throw new Error("Preview reference scope mismatch.");
      return { reference, refused, encoded: raw, blocked: false };
    } catch {
      return { reference: null, refused: false, encoded: null, blocked: true };
    }
  });
  const [reference, setReference] = useState<PharmacyCataloguePreviewRecovery | null>(
    initial.reference,
  );
  const [refused, setRefused] = useState(initial.refused);
  const stored = useRef(initial.encoded);
  const [receipt, setReceipt] = useState<PharmacyCataloguePreview | null>(null);
  const [notice, setNotice] = useState<string | null>(
    initial.blocked
      ? "The original preview reference could not be read. Keep this tab and check browser storage access."
      : initial.refused
        ? "The original preview was refused. Refresh the source and reset its mapping before staging a new command."
        : null,
  );
  const [error, setError] = useState<unknown>(null);
  const mutation = useMutation({
    mutationKey: pharmacyKey(scope, "catalogue-preview-command", scope.subject, source.id),
    mutationFn: (operation: () => Promise<void>) => operation(),
    retry: false,
    gcTime: 0,
  });
  const inFlight = useRef(false);
  const controller = useRef(new AbortController());
  useEffect(() => {
    controller.current = new AbortController();
    const unsubscribe = onTenantTransition(() => {
      if (tenantTransitionPending()) controller.current.abort();
      else if (controller.current.signal.aborted) controller.current = new AbortController();
    });
    return () => {
      controller.current.abort();
      unsubscribe();
    };
  }, []);

  function retain(value: PharmacyCataloguePreviewRecovery, refusal = false) {
    const encoded = JSON.stringify(
      refusal ? { version: 1, state: "refused", reference: value } : value,
    );
    if (sessionStorage.getItem(storageKey) !== stored.current)
      throw new Error("The original preview reference changed.");
    sessionStorage.setItem(storageKey, encoded);
    if (sessionStorage.getItem(storageKey) !== encoded)
      throw new Error("Original preview reference retention failed.");
    stored.current = encoded;
    setReference(value);
    setRefused(refusal);
  }
  function clear() {
    if (sessionStorage.getItem(storageKey) !== stored.current)
      throw new Error("The original preview reference changed.");
    sessionStorage.removeItem(storageKey);
    if (sessionStorage.getItem(storageKey) !== null)
      throw new Error("The original preview reference could not be cleared.");
    stored.current = null;
    setReference(null);
    setRefused(false);
  }
  async function confirm(value: PharmacyCataloguePreviewRecovery, signal: AbortSignal) {
    signal.throwIfAborted();
    const current = await recoverPharmacyCataloguePreview(scope, value, signal);
    signal.throwIfAborted();
    clear();
    setReceipt(current);
  }
  async function run(operation: (signal: AbortSignal) => Promise<void>) {
    if (inFlight.current || initial.blocked || controller.current.signal.aborted) return;
    inFlight.current = true;
    const signal = controller.current.signal;
    setError(null);
    setNotice(null);
    setReceipt(null);
    try {
      await mutation.mutateAsync(() => operation(signal));
    } catch (failure) {
      if (!signal.aborted) {
        setError(failure);
        setNotice(
          refused
            ? "The refused preview reference is retained. Refresh import history and check the current source before resetting its mapping."
            : "The original preview could not be confirmed. Check its status before staging again. Only the exact original mapping can be replayed.",
        );
      }
    } finally {
      inFlight.current = false;
    }
  }
  return {
    reference,
    refused,
    receipt,
    notice,
    error,
    busy: mutation.isPending,
    blocked: initial.blocked,
    stage: (input: PharmacyCataloguePreviewInput) => {
      if (receipt || refused) return Promise.resolve();
      return run(async (signal) => {
        const original =
          reference ??
          (await createPharmacyCataloguePreviewRecovery(source, newPharmacyId(), input, signal));
        await verifyPharmacyCataloguePreviewRecoveryInput(original, source, input, signal);
        signal.throwIfAborted();
        retain(original);
        try {
          await recordPharmacyCataloguePreview(
            scope,
            original.batch_id,
            original.preview_id,
            input,
            signal,
          );
        } catch (failure) {
          signal.throwIfAborted();
          if (
            failure instanceof ApiError &&
            failure.status === 409 &&
            failure.code === "catalogue_import_conflict"
          ) {
            retain(original, true);
            setNotice(
              "The original preview was refused. Refresh the source and reset its mapping before staging a new command.",
            );
            return;
          }
          throw failure;
        }
        await confirm(original, signal);
      });
    },
    recover: () =>
      run(async (signal) => {
        if (reference) await confirm(reference, signal);
      }),
    resetRefused: async () => {
      if (!reference || !refused) return false;
      let reset = false;
      await run(async (signal) => {
        const current = await readPharmacyCatalogueSource(scope, reference.batch_id, signal);
        signal.throwIfAborted();
        if (
          current.source_status !== "available" ||
          current.source_version !== source.source_version ||
          current.file_id.toLowerCase() !== source.file_id.toLowerCase() ||
          current.sha256 !== source.sha256
        )
          throw new Error("Refresh import history before resetting this mapping.");
        clear();
        reset = true;
      });
      return reset;
    },
    startAnother: () => {
      if (!inFlight.current && !reference && receipt) {
        setReceipt(null);
        setNotice(null);
        setError(null);
      }
    },
  };
}
