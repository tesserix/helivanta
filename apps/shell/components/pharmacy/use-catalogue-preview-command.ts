"use client";

import { useMutation } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import {
  createPharmacyCataloguePreviewRecovery,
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
      const reference = raw ? pharmacyCataloguePreviewRecoverySchema.parse(JSON.parse(raw)) : null;
      if (reference && reference.batch_id.toLowerCase() !== source.id.toLowerCase())
        throw new Error("Preview reference scope mismatch.");
      return { reference, blocked: false };
    } catch {
      return { reference: null, blocked: true };
    }
  });
  const [reference, setReference] = useState<PharmacyCataloguePreviewRecovery | null>(
    initial.reference,
  );
  const [receipt, setReceipt] = useState<PharmacyCataloguePreview | null>(null);
  const [notice, setNotice] = useState<string | null>(
    initial.blocked
      ? "The original preview reference could not be read. Keep this tab and check browser storage access."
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

  function retain(value: PharmacyCataloguePreviewRecovery) {
    const encoded = JSON.stringify(value);
    if (sessionStorage.getItem(storageKey) !== (reference ? JSON.stringify(reference) : null))
      throw new Error("The original preview reference changed.");
    sessionStorage.setItem(storageKey, encoded);
    if (sessionStorage.getItem(storageKey) !== encoded)
      throw new Error("Original preview reference retention failed.");
    setReference(value);
  }
  async function confirm(value: PharmacyCataloguePreviewRecovery, signal: AbortSignal) {
    signal.throwIfAborted();
    const current = await recoverPharmacyCataloguePreview(scope, value, signal);
    signal.throwIfAborted();
    if (sessionStorage.getItem(storageKey) !== JSON.stringify(value))
      throw new Error("The original preview reference changed.");
    sessionStorage.removeItem(storageKey);
    if (sessionStorage.getItem(storageKey) !== null)
      throw new Error("The original preview reference could not be cleared.");
    setReference(null);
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
          "The original preview could not be confirmed. Check its status before staging again. Only the exact original mapping can be replayed.",
        );
      }
    } finally {
      inFlight.current = false;
    }
  }
  return {
    reference,
    receipt,
    notice,
    error,
    busy: mutation.isPending,
    blocked: initial.blocked,
    stage: (input: PharmacyCataloguePreviewInput) => {
      if (receipt) return Promise.resolve();
      return run(async (signal) => {
        const original =
          reference ??
          (await createPharmacyCataloguePreviewRecovery(source, newPharmacyId(), input, signal));
        await verifyPharmacyCataloguePreviewRecoveryInput(original, source, input, signal);
        signal.throwIfAborted();
        retain(original);
        await recordPharmacyCataloguePreview(
          scope,
          original.batch_id,
          original.preview_id,
          input,
          signal,
        );
        await confirm(original, signal);
      });
    },
    recover: () =>
      run(async (signal) => {
        if (reference) await confirm(reference, signal);
      }),
    startAnother: () => {
      if (!inFlight.current && !reference && receipt) {
        setReceipt(null);
        setNotice(null);
        setError(null);
      }
    },
  };
}
