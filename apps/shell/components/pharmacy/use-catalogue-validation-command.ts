"use client";

import "@/lib/csp-zod";
import { z } from "zod";
import { useMutation } from "@tanstack/react-query";
import { useEffect, useReducer, useRef, useState } from "react";
import {
  ApiError,
  retryPharmacyCatalogueValidation,
  retryPharmacyCatalogueValidationChunk,
  createPharmacyCatalogueValidationRecovery,
  createPharmacyCatalogueValidationChunkRecovery,
  recordPharmacyCatalogueValidationChunk,
  recoverPharmacyCatalogueValidationChunk,
  newPharmacyId,
  onTenantTransition,
  tenantTransitionPending,
  pharmacyCatalogueValidationRecoverySchema,
  pharmacyCatalogueValidationChunkRecoverySchema,
  pharmacyKey,
  readPharmacyCatalogueValidationHead,
  readPharmacyCatalogueValidationProgress,
  recordPharmacyCatalogueValidation,
  recoverPharmacyCatalogueValidation,
  type PharmacyCatalogueValidationPreviewScope,
} from "@helivanta/api";

type Receipt = Awaited<ReturnType<typeof recoverPharmacyCatalogueValidation>>;
type Progress = Awaited<ReturnType<typeof readPharmacyCatalogueValidationProgress>>;
const retainedSchema = z
  .object({
    version: z.literal(1),
    validation_id: z.string().uuidv7(),
    preparation: pharmacyCatalogueValidationRecoverySchema,
    prepared: z.boolean(),
    chunk: pharmacyCatalogueValidationChunkRecoverySchema.nullable(),
    refused: z.enum(["preparation", "chunk"]).nullable(),
  })
  .strict();
type Reference = z.infer<typeof retainedSchema>;

export function useCatalogueValidationCommand(
  scope: PharmacyCatalogueValidationPreviewScope,
  previewVersion: number,
) {
  const storageKey = JSON.stringify(
    pharmacyKey(
      scope,
      "catalogue-validation-recovery",
      scope.subject,
      scope.batchId,
      scope.previewId,
    ),
  );
  const [binding] = useState(storageKey);
  const [initial] = useState(() => {
    try {
      const encoded = sessionStorage.getItem(storageKey);
      return {
        encoded,
        reference: encoded === null ? null : retainedSchema.parse(JSON.parse(encoded)),
        blocked: false,
      };
    } catch {
      return { encoded: null, reference: null, blocked: true };
    }
  });
  const [reference, setReference] = useState<Reference | null>(initial.reference);
  const current = useRef(initial.reference);
  const encoded = useRef(initial.encoded);
  const [loaded, setLoaded] = useState(false);
  const [receipt, setReceipt] = useState<Receipt | null>(null);
  const [progress, setProgress] = useState<Progress | null>(null);
  const [notice, setNotice] = useState<string | null>(
    initial.blocked
      ? "The original check reference could not be read. Keep this tab and check browser storage access."
      : null,
  );
  const [error, setError] = useState<unknown>(null);
  const inFlight = useRef(false);
  const mounted = useRef(true);
  const controller = useRef(new AbortController());
  const [, bump] = useReducer((value: number) => value + 1, 0);
  const mutation = useMutation({
    mutationKey: pharmacyKey(
      scope,
      "catalogue-validation-command",
      scope.subject,
      scope.batchId,
      scope.previewId,
    ),
    mutationFn: (operation: () => Promise<void>) => operation(),
    retry: false,
    gcTime: 0,
  });
  useEffect(() => {
    mounted.current = true;
    controller.current = new AbortController();
    if (storageKey !== binding) controller.current.abort();
    const unsubscribe = onTenantTransition(() => {
      if (tenantTransitionPending()) {
        controller.current.abort();
        setLoaded(false);
        setReceipt(null);
        setProgress(null);
        setError(null);
      } else if (controller.current.signal.aborted) controller.current = new AbortController();
      bump();
    });
    return () => {
      mounted.current = false;
      controller.current.abort();
      unsubscribe();
    };
  }, [storageKey, binding]);
  const visible = storageKey === binding && !tenantTransitionPending();
  function retain(value: Reference) {
    const saved = JSON.stringify(retainedSchema.parse(value));
    if (sessionStorage.getItem(storageKey) !== encoded.current)
      throw new Error("The original check reference changed.");
    sessionStorage.setItem(storageKey, saved);
    if (sessionStorage.getItem(storageKey) !== saved)
      throw new Error("Original check reference retention failed.");
    encoded.current = saved;
    current.current = value;
    setReference(value);
  }
  function clear() {
    if (sessionStorage.getItem(storageKey) !== encoded.current)
      throw new Error("The original check reference changed.");
    sessionStorage.removeItem(storageKey);
    if (sessionStorage.getItem(storageKey) !== null)
      throw new Error("The original check reference could not be cleared.");
    encoded.current = null;
    current.current = null;
    setReference(null);
    setReceipt(null);
    setProgress(null);
  }
  async function admit<T>(value: Reference, signal: AbortSignal, operation: () => Promise<T>) {
    signal.throwIfAborted();
    try {
      return await operation();
    } catch (failure) {
      signal.throwIfAborted();
      if (
        failure instanceof ApiError &&
        failure.status === 409 &&
        failure.code === "catalogue_import_conflict"
      )
        retain({ ...value, refused: value.chunk ? "chunk" : "preparation" });
      throw failure;
    }
  }
  async function confirm(value: Reference, signal: AbortSignal) {
    const active = { ...scope, validationId: value.validation_id };
    const found = await recoverPharmacyCatalogueValidation(active, value.preparation, signal);
    signal.throwIfAborted();
    retain({ ...value, prepared: true, refused: value.chunk ? value.refused : null });
    setReceipt(found);
    const chunk = value.chunk
      ? await recoverPharmacyCatalogueValidationChunk(active, value.chunk, signal)
      : null;
    const status = await readPharmacyCatalogueValidationProgress(active, signal);
    signal.throwIfAborted();
    if (chunk && status.processed_row_count < chunk.next_offset)
      throw new Error("Current progress did not confirm the original check.");
    if (value.chunk) retain({ ...value, prepared: true, chunk: null, refused: null });
    setProgress(status);
    setLoaded(true);
  }
  async function adopt(found: Receipt, signal: AbortSignal) {
    const preparation = await createPharmacyCatalogueValidationRecovery(
      { ...scope, validationId: found.id },
      found.input,
    );
    signal.throwIfAborted();
    const value: Reference = {
      version: 1,
      validation_id: found.id,
      preparation,
      prepared: true,
      chunk: null,
      refused: null,
    };
    retain(value);
    await confirm(value, signal);
  }
  async function run(operation: (signal: AbortSignal) => Promise<void>) {
    if (inFlight.current || initial.blocked || !visible || controller.current.signal.aborted)
      return;
    inFlight.current = true;
    const signal = controller.current.signal;
    setLoaded(false);
    setError(null);
    setNotice(null);
    try {
      await mutation.mutateAsync(() => operation(signal));
    } catch (failure) {
      if (!signal.aborted) {
        setError(failure);
        setNotice(
          "The original check could not be confirmed. Check its status before continuing. Keep this tab open.",
        );
      }
    } finally {
      inFlight.current = false;
      if (
        mounted.current &&
        signal.aborted &&
        controller.current.signal === signal &&
        !tenantTransitionPending()
      )
        controller.current = new AbortController();
    }
  }
  return {
    loaded: visible && loaded,
    reference: visible ? reference : null,
    receipt: visible ? receipt : null,
    progress: visible ? progress : null,
    notice: visible ? notice : null,
    error: visible ? error : null,
    busy: visible && mutation.isPending,
    blocked: initial.blocked || !visible,
    prepare: () =>
      run(async (signal) => {
        const previous = current.current;
        const another =
          previous?.prepared &&
          !previous.chunk &&
          !previous.refused &&
          receipt?.id === previous.validation_id &&
          progress &&
          ["empty", "review_required", "source_changed", "input_changed"].includes(progress.state);
        if (previous && !another) return;
        const head = await readPharmacyCatalogueValidationHead(scope, signal);
        signal.throwIfAborted();
        if (!another && head.validation) {
          await adopt(head.validation, signal);
          return;
        }
        const validationId = newPharmacyId();
        const active = { ...scope, validationId };
        const input = { preview_version: previewVersion, expected_version: head.version };
        const preparation = await createPharmacyCatalogueValidationRecovery(active, input);
        signal.throwIfAborted();
        const value: Reference = {
          version: 1,
          validation_id: validationId,
          preparation,
          prepared: false,
          chunk: null,
          refused: null,
        };
        retain(value);
        await admit(value, signal, () => recordPharmacyCatalogueValidation(active, input, signal));
        signal.throwIfAborted();
        await confirm(value, signal);
      }),
    load: () =>
      run(async (signal) => {
        if (current.current) {
          await confirm(current.current, signal);
          return;
        }
        const head = await readPharmacyCatalogueValidationHead(scope, signal);
        signal.throwIfAborted();
        if (head.validation) await adopt(head.validation, signal);
        signal.throwIfAborted();
        setLoaded(true);
      }),
    recover: () =>
      run(async (signal) => {
        if (current.current) await confirm(current.current, signal);
      }),
    retryOriginal: () =>
      run(async (signal) => {
        const value = current.current;
        if (!value) return;
        try {
          await confirm(value, signal);
          return;
        } catch (failure) {
          if (!(failure instanceof ApiError) || failure.status !== 404) throw failure;
        }
        if (value.refused) return;
        await readPharmacyCatalogueValidationHead(scope, signal);
        signal.throwIfAborted();
        retain(value);
        const active = { ...scope, validationId: value.validation_id };
        if (value.chunk)
          await admit(value, signal, () =>
            retryPharmacyCatalogueValidationChunk(active, value.chunk!, signal),
          );
        else if (!value.prepared)
          await admit(value, signal, () =>
            retryPharmacyCatalogueValidation(active, value.preparation, signal),
          );
        signal.throwIfAborted();
        await confirm(value, signal);
      }),
    resetRefused: async () => {
      let reset = false;
      await run(async (signal) => {
        const value = current.current;
        if (!value?.refused) return;
        try {
          await confirm(value, signal);
          return;
        } catch (failure) {
          if (!(failure instanceof ApiError) || failure.status !== 404) throw failure;
        }
        const head = await readPharmacyCatalogueValidationHead(scope, signal);
        signal.throwIfAborted();
        if (!value.chunk) {
          if (head.validation?.id === value.validation_id) {
            await confirm(value, signal);
            return;
          }
          clear();
          reset = true;
          return;
        }
        const status = await readPharmacyCatalogueValidationProgress(
          { ...scope, validationId: value.validation_id },
          signal,
        );
        signal.throwIfAborted();
        retain({ ...value, prepared: true, chunk: null, refused: null });
        setProgress(status);
        setLoaded(true);
        reset = true;
      });
      return reset;
    },
    pause: () => {
      if (!inFlight.current) return;
      controller.current.abort();
      setNotice("Waiting stopped. Check the original result before continuing.");
    },
    process: () =>
      run(async (signal) => {
        let value = current.current;
        if (!value?.prepared || value.chunk || value.refused || receipt?.id !== value.validation_id)
          return;
        const active = { ...scope, validationId: value.validation_id };
        let status = await readPharmacyCatalogueValidationProgress(active, signal);
        signal.throwIfAborted();
        setProgress(status);
        setLoaded(true);
        for (
          let index = 0;
          index < 100 && (status.state === "prepared" || status.state === "processing");
          index++
        ) {
          const chunk = await createPharmacyCatalogueValidationChunkRecovery(
            active,
            newPharmacyId(),
            { expected_offset: status.processed_row_count },
          );
          signal.throwIfAborted();
          setLoaded(false);
          value = { ...value, chunk };
          retain(value);
          const pending = value;
          const accepted = await admit(pending, signal, () =>
            recordPharmacyCatalogueValidationChunk(
              active,
              chunk.command_id,
              { expected_offset: chunk.expected_offset },
              signal,
            ),
          );
          signal.throwIfAborted();
          status = await readPharmacyCatalogueValidationProgress(active, signal);
          signal.throwIfAborted();
          if (status.processed_row_count < accepted.next_offset)
            throw new Error("Current progress did not confirm the original check.");
          value = { ...value, chunk: null };
          retain(value);
          setProgress(status);
          setLoaded(true);
        }
      }),
  };
}
