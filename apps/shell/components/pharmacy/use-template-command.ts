"use client";

import "@/lib/csp-zod";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  ApiError,
  createPharmacyTemplateRecovery,
  newPharmacyId,
  pharmacyCatalogueTemplateInputSchema,
  pharmacyTemplateRecoverySchema,
  recordPharmacyTemplateRevision,
  recoverPharmacyTemplateCommand,
  type PharmacyTemplateInput,
  type PharmacyTemplateRecovery,
  type PharmacyTemplateRevision,
  type PharmacyTemplateScope,
} from "@helivanta/api";

export function templateCommandKey(scope: PharmacyTemplateScope) {
  return `helivanta:template-command:v1:${JSON.stringify([
    scope.tenantId.toLowerCase(),
    scope.subject,
    scope.pharmacyId.toLowerCase(),
    scope.outletId.toLowerCase(),
  ])}`;
}
function readReference(key: string) {
  try {
    const stored = sessionStorage.getItem(key);
    return {
      reference: stored === null ? null : pharmacyTemplateRecoverySchema.parse(JSON.parse(stored)),
      error: "",
    };
  } catch {
    return {
      reference: null,
      error:
        "The original template recovery reference is unavailable or invalid. Restore it before submitting another command.",
    };
  }
}

// Mount inside a workspace keyed by the verified account and exact outlet.
export function useTemplateCommand({
  scope,
  canWrite,
  onVerified,
}: {
  scope: PharmacyTemplateScope;
  canWrite: boolean;
  onVerified: (receipt: PharmacyTemplateRevision) => void;
}) {
  const storageKey = templateCommandKey(scope);
  const [initial] = useState(() => readReference(storageKey));
  const [reference, setReference] = useState(initial.reference);
  const [attempt, setAttempt] = useState<PharmacyTemplateInput | null>(null);
  const [missing, setMissing] = useState(false);
  const [refused, setRefused] = useState(false);
  const uncertain = useRef(initial.reference !== null);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const locked = useRef(false);
  const current = useRef({ canWrite, onVerified });
  useLayoutEffect(() => {
    current.current = { canWrite, onVerified };
  }, [canWrite, onVerified]);
  const controller = useRef<AbortController | null>(null);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      controller.current?.abort();
    };
  }, []);

  function finish(receipt: PharmacyTemplateRevision, retained: PharmacyTemplateRecovery) {
    try {
      const stored = readReference(storageKey);
      if (stored.error || JSON.stringify(stored.reference) !== JSON.stringify(retained))
        throw new Error("Recovery reference changed");
      sessionStorage.removeItem(storageKey);
    } catch {
      setNotice(
        "The template was verified, but its recovery reference could not be cleared. Check the original again before continuing.",
      );
      return;
    }
    setReference(null);
    setAttempt(null);
    setMissing(false);
    setRefused(false);
    uncertain.current = false;
    setNotice("Template version verified. Review its recorded requirements.");
    current.current.onVerified(receipt);
  }
  async function execute(retained: PharmacyTemplateRecovery, intent: PharmacyTemplateInput | null) {
    const request = new AbortController();
    controller.current = request;
    setBusy(true);
    setMissing(false);
    setRefused(false);
    if (!intent) uncertain.current = true;
    setNotice("");
    try {
      const receipt = intent
        ? await recordPharmacyTemplateRevision(
            scope,
            retained.template_id,
            retained.command_id,
            intent,
            request.signal,
          )
        : await recoverPharmacyTemplateCommand(scope, retained, request.signal);
      if (alive.current && !request.signal.aborted) finish(receipt, retained);
    } catch (error) {
      if (!alive.current || request.signal.aborted) return;
      if (
        intent &&
        !uncertain.current &&
        error instanceof ApiError &&
        [400, 401, 403, 404, 409, 422].includes(error.status)
      ) {
        setRefused(true);
        setNotice(
          "The original command was refused before a template version was recorded. Refresh current access and source versions before preparing another command.",
        );
      } else if (!intent && error instanceof ApiError && error.status === 404) {
        setMissing(true);
        setNotice(
          "The original result is not visible yet. It may still commit. Retry only its exact original intent and reference.",
        );
      } else {
        uncertain.current = true;
        setNotice(
          "The template outcome is unconfirmed. Keep the original reference and check its recorded result before continuing.",
        );
      }
    } finally {
      locked.current = false;
      if (alive.current) setBusy(false);
    }
  }
  return {
    reference,
    storageError: initial.error,
    notice,
    missing,
    refused,
    busy,
    hasIntent: attempt !== null,
    dismissRefused() {
      if (locked.current || !refused || uncertain.current || !reference) return;
      try {
        const stored = readReference(storageKey);
        if (stored.error || JSON.stringify(stored.reference) !== JSON.stringify(reference))
          throw new Error("Reference changed");
        sessionStorage.removeItem(storageKey);
        setReference(null);
        setAttempt(null);
        setRefused(false);
        setNotice(
          "The refused command reference was cleared. Refresh the current template and source observations before trying again.",
        );
      } catch {
        setNotice(
          "The refused reference could not be cleared. Keep it and reopen this workspace before continuing.",
        );
      }
    },
    async submit(template: string, input: PharmacyTemplateInput) {
      if (
        locked.current ||
        !current.current.canWrite ||
        initial.error ||
        (reference && (!missing || attempt))
      )
        return;
      locked.current = true;
      setBusy(true);
      try {
        const intent = pharmacyCatalogueTemplateInputSchema.parse(input);
        const candidate = await createPharmacyTemplateRecovery(
          template,
          reference?.command_id ?? newPharmacyId(),
          intent,
        );
        if (!alive.current || !current.current.canWrite) return;
        if (reference && JSON.stringify(candidate) !== JSON.stringify(reference)) {
          setNotice(
            "Re-enter the exact original template, version and intent before retrying its command.",
          );
          return;
        }
        const stored = readReference(storageKey);
        if (stored.error || JSON.stringify(stored.reference) !== JSON.stringify(reference)) {
          setNotice(
            "The saved recovery reference changed. Reopen this workspace and check the original command.",
          );
          return;
        }
        sessionStorage.setItem(storageKey, JSON.stringify(candidate));
        if (sessionStorage.getItem(storageKey) !== JSON.stringify(candidate))
          throw new Error("Reference not retained");
        setReference(candidate);
        setAttempt(intent);
        await execute(candidate, intent);
      } catch {
        if (alive.current)
          setNotice(
            "Valid intent and working session storage are required. No new template command has been submitted.",
          );
      } finally {
        locked.current = false;
        if (alive.current) setBusy(false);
      }
    },
    async check() {
      if (locked.current || !reference || initial.error) return;
      locked.current = true;
      await execute(reference, null);
    },
    async retryExact() {
      if (
        locked.current ||
        !reference ||
        !attempt ||
        !missing ||
        !current.current.canWrite ||
        initial.error
      )
        return;
      locked.current = true;
      await execute(reference, attempt);
    },
  };
}
