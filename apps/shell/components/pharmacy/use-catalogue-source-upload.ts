"use client";

import { useEffect, useRef, useState } from "react";
import {
  createPharmacyCatalogueSourceRecovery,
  newPharmacyId,
  onTenantTransition,
  tenantTransitionPending,
  pharmacyCatalogueSourceRecoverySchema,
  pharmacyKey,
  preparePharmacyCatalogueSourceInput,
  recordPharmacyCatalogueSource,
  recoverPharmacyCatalogueSource,
  uploadPharmacyCatalogueSource,
  verifyPharmacyCatalogueSourceRecoveryInput,
  type PharmacyCatalogueSource,
  type PharmacyCatalogueSourceInput,
  type PharmacyCatalogueSourceRecovery,
  type PharmacyCatalogueSourceScope,
} from "@helivanta/api";

type ContentType = PharmacyCatalogueSourceInput["content_type"];

export function useCatalogueSourceUpload(scope: PharmacyCatalogueSourceScope) {
  const storageKey = JSON.stringify(pharmacyKey(scope, "catalogue-source-recovery", scope.subject));
  const [initial] = useState(() => {
    try {
      const raw = sessionStorage.getItem(storageKey);
      return {
        reference: raw ? pharmacyCatalogueSourceRecoverySchema.parse(JSON.parse(raw)) : null,
        blocked: false,
      };
    } catch {
      return { reference: null, blocked: true };
    }
  });
  const [reference, setReference] = useState<PharmacyCatalogueSourceRecovery | null>(
    initial.reference,
  );
  const [source, setSource] = useState<PharmacyCatalogueSource | null>(null);
  const [notice, setNotice] = useState<string | null>(
    initial.blocked
      ? "The retained source reference could not be read. Keep this tab and check browser storage access."
      : null,
  );
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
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

  function retain(value: PharmacyCatalogueSourceRecovery) {
    const encoded = JSON.stringify(value);
    const previous = sessionStorage.getItem(storageKey);
    if (previous !== (reference ? JSON.stringify(reference) : null))
      throw new Error("The retained source reference changed.");
    sessionStorage.setItem(storageKey, encoded);
    if (sessionStorage.getItem(storageKey) !== encoded)
      throw new Error("Source reference retention failed.");
    setReference(value);
  }
  async function confirm(value: PharmacyCatalogueSourceRecovery, signal: AbortSignal) {
    const current = await recoverPharmacyCatalogueSource(scope, value, signal);
    signal.throwIfAborted();
    if (sessionStorage.getItem(storageKey) !== JSON.stringify(value))
      throw new Error("The retained source reference changed.");
    if (current.source_status !== "upload_pending") {
      sessionStorage.removeItem(storageKey);
      setReference(null);
    }
    setSource(current);
  }
  async function run(operation: (signal: AbortSignal) => Promise<void>) {
    if (inFlight.current || initial.blocked || controller.current.signal.aborted) return;
    inFlight.current = true;
    const signal = controller.current.signal;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await operation(signal);
    } catch (failure) {
      if (!signal.aborted) {
        setSource(null);
        setError(failure);
        setNotice(
          "The original source could not be confirmed. Check your access and use the exact original file and format before continuing.",
        );
      }
    } finally {
      inFlight.current = false;
      if (!controller.current.signal.aborted) setBusy(false);
    }
  }
  return {
    reference,
    source,
    notice,
    error,
    busy,
    blocked: initial.blocked,
    startAnother: () => {
      if (!inFlight.current && !reference && source && source.source_status !== "upload_pending") {
        setSource(null);
        setNotice(null);
        setError(null);
      }
    },
    prepare: (file: File, contentType: ContentType) =>
      run(async (signal) => {
        if (source && source.source_status !== "upload_pending") return;
        const input = await preparePharmacyCatalogueSourceInput(
          reference?.file_id ?? newPharmacyId(),
          file,
          contentType,
          signal,
        );
        const original =
          reference ??
          (await createPharmacyCatalogueSourceRecovery(newPharmacyId(), input, signal));
        await verifyPharmacyCatalogueSourceRecoveryInput(original, input, signal);
        signal.throwIfAborted();
        retain(original);
        await recordPharmacyCatalogueSource(scope, original.batch_id, input, signal);
        await confirm(original, signal);
      }),
    recover: () =>
      run(async (signal) => {
        if (!reference) return;
        await confirm(reference, signal);
      }),
    upload: (file: File, contentType: ContentType) =>
      run(async (signal) => {
        if (!reference || source?.source_status !== "upload_pending") return;
        const input = await preparePharmacyCatalogueSourceInput(
          reference.file_id,
          file,
          contentType,
          signal,
        );
        await verifyPharmacyCatalogueSourceRecoveryInput(reference, input, signal);
        await uploadPharmacyCatalogueSource(scope, reference.batch_id, input, file, signal);
        await confirm(reference, signal);
      }),
  };
}
