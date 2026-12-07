"use client";

import { useEffect, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  ApiError,
  createPharmacyCatalogueMappingRecovery,
  newPharmacyId,
  onTenantTransition,
  pharmacyCatalogueMappingRecoverySchema,
  pharmacyKey,
  recordPharmacyCatalogueMapping,
  recoverPharmacyCatalogueMapping,
  tenantTransitionPending,
  verifyPharmacyCatalogueMappingRecoveryInput,
  type PharmacyCatalogueMapping,
  type PharmacyCatalogueMappingInput,
  type PharmacyCatalogueMappingRecovery,
  type PharmacyCatalogueMappingScope,
} from "@helivanta/api";

export function useCatalogueMappingSave(scope: PharmacyCatalogueMappingScope, profileId?: string) {
  const storageKey = JSON.stringify(
    profileId
      ? pharmacyKey(
          scope,
          "catalogue-mapping-revision-save",
          scope.subject,
          profileId.toLowerCase(),
        )
      : pharmacyKey(scope, "catalogue-mapping-save", scope.subject),
  );
  const [initial] = useState(() => {
    try {
      const encoded = sessionStorage.getItem(storageKey);
      const reference =
        encoded === null ? null : pharmacyCatalogueMappingRecoverySchema.parse(JSON.parse(encoded));
      if (profileId) {
        pharmacyCatalogueMappingRecoverySchema.shape.profile_id.parse(profileId);
        if (reference && reference.profile_id.toLowerCase() !== profileId.toLowerCase())
          throw new Error("Mapping reference changed profile.");
      }
      return { reference, encoded, blocked: false };
    } catch {
      return { reference: null, encoded: null, blocked: true };
    }
  });
  const [reference, setReference] = useState(initial.reference);
  const retained = useRef(initial.reference);
  const stored = useRef(initial.encoded);
  const [receipt, setReceipt] = useState<PharmacyCatalogueMapping | null>(null);
  const confirmed = useRef(false);
  const refusedOriginal = useRef(false);
  const [refused, setRefused] = useState(false);
  const [notice, setNotice] = useState<string | null>(
    initial.blocked
      ? "The original mapping reference could not be read. Keep this tab and check browser storage access."
      : null,
  );
  const inFlight = useRef(false);
  const controller = useRef(new AbortController());
  const mutation = useMutation({
    mutationKey: pharmacyKey(
      scope,
      "catalogue-mapping-save-command",
      scope.subject,
      profileId ?? "new",
    ),
    mutationFn: (operation: () => Promise<void>) => operation(),
    retry: false,
    gcTime: 0,
  });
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
  function retain(value: PharmacyCatalogueMappingRecovery) {
    const encoded = JSON.stringify(value);
    if (sessionStorage.getItem(storageKey) !== stored.current)
      throw new Error("Mapping reference changed.");
    sessionStorage.setItem(storageKey, encoded);
    if (sessionStorage.getItem(storageKey) !== encoded)
      throw new Error("Mapping reference could not be retained.");
    stored.current = encoded;
    retained.current = value;
    setReference(value);
  }
  async function confirm(value: PharmacyCatalogueMappingRecovery, signal: AbortSignal) {
    const original = await recoverPharmacyCatalogueMapping(scope, value, signal);
    signal.throwIfAborted();
    if (sessionStorage.getItem(storageKey) !== stored.current)
      throw new Error("Mapping reference changed.");
    sessionStorage.removeItem(storageKey);
    if (sessionStorage.getItem(storageKey) !== null)
      throw new Error("Mapping reference could not be cleared.");
    stored.current = null;
    retained.current = null;
    confirmed.current = true;
    refusedOriginal.current = false;
    setRefused(false);
    setReference(null);
    setReceipt(original);
  }
  async function run(operation: (signal: AbortSignal) => Promise<void>) {
    if (
      inFlight.current ||
      initial.blocked ||
      confirmed.current ||
      controller.current.signal.aborted
    )
      return;
    inFlight.current = true;
    const signal = controller.current.signal;
    setNotice(null);
    try {
      await mutation.mutateAsync(() => operation(signal));
    } catch {
      if (!signal.aborted)
        setNotice(
          "The original mapping save could not be confirmed. Check its status before saving again. Only the exact original input can be replayed.",
        );
    } finally {
      inFlight.current = false;
    }
  }
  function save(input: PharmacyCatalogueMappingInput, revision: boolean) {
    return run(async (signal) => {
      if (refusedOriginal.current) return;
      if (
        revision !== Boolean(profileId) ||
        (revision ? input.expected_version < 1 : input.expected_version !== 0)
      )
        throw new Error("Choose the original mapping and expected version.");
      const original =
        retained.current ??
        (await createPharmacyCatalogueMappingRecovery(
          profileId ?? newPharmacyId(),
          newPharmacyId(),
          input,
          signal,
        ));
      if (profileId && original.profile_id.toLowerCase() !== profileId.toLowerCase())
        throw new Error("Mapping reference changed profile.");
      const body = await verifyPharmacyCatalogueMappingRecoveryInput(original, input, signal);
      signal.throwIfAborted();
      retain(original);
      try {
        await recordPharmacyCatalogueMapping(
          scope,
          original.profile_id,
          original.revision_id,
          body,
          signal,
        );
      } catch (error) {
        if (
          revision &&
          !signal.aborted &&
          error instanceof ApiError &&
          error.status === 409 &&
          error.code === "catalogue_mapping_conflict"
        ) {
          refusedOriginal.current = true;
          setRefused(true);
        }
        throw error;
      }
      signal.throwIfAborted();
      await confirm(original, signal);
    });
  }
  return {
    reference,
    receipt,
    notice,
    blocked: initial.blocked,
    refused,
    busy: mutation.isPending,
    saveNew: (input: PharmacyCatalogueMappingInput) => save(input, false),
    saveRevision: (input: PharmacyCatalogueMappingInput) => save(input, true),
    resetRefused: async () => {
      if (
        !refusedOriginal.current ||
        inFlight.current ||
        confirmed.current ||
        !retained.current ||
        controller.current.signal.aborted
      )
        return false;
      try {
        if (sessionStorage.getItem(storageKey) !== stored.current)
          throw new Error("Mapping reference changed.");
        sessionStorage.removeItem(storageKey);
        if (sessionStorage.getItem(storageKey) !== null)
          throw new Error("Mapping reference could not be cleared.");
        stored.current = null;
        retained.current = null;
        refusedOriginal.current = false;
        setReference(null);
        setRefused(false);
        setNotice(null);
        return true;
      } catch {
        setNotice(
          "The refused mapping reference could not be cleared. Keep this tab and check browser storage access.",
        );
        return false;
      }
    },
    recover: () =>
      run(async (signal) => {
        const original = retained.current;
        if (original) await confirm(original, signal);
      }),
  };
}
