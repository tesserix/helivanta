"use client";

import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  onTenantTransition,
  tenantTransitionPending,
  pharmacyKey,
  readPharmacyCatalogueMappingHead,
  type PharmacyCatalogueMapping,
  type PharmacyCatalogueMappingScope,
} from "@helivanta/api";

type Options = {
  scope: PharmacyCatalogueMappingScope;
  contentType: PharmacyCatalogueMapping["content_type"];
  headers: readonly string[];
  canApply: boolean;
  onApply: (mapping: PharmacyCatalogueMapping) => void;
};
export function useCatalogueMappingSelection(options: Options) {
  const current = useRef(options);
  const controller = useRef<AbortController | null>(null);
  const inFlight = useRef(false);
  const [notice, setNotice] = useState<string | null>(null);
  useLayoutEffect(() => {
    current.current = options;
    if (!options.canApply) controller.current?.abort();
  }, [options]);
  useEffect(() => {
    const unsubscribe = onTenantTransition(() => {
      if (tenantTransitionPending()) controller.current?.abort();
    });
    return () => {
      controller.current?.abort();
      unsubscribe();
    };
  }, []);
  const mutation = useMutation({
    mutationKey: pharmacyKey(options.scope, "catalogue-mapping-selection", options.scope.subject),
    retry: false,
    gcTime: 0,
    mutationFn: async (chosen: PharmacyCatalogueMapping) => {
      const start = current.current;
      const operation = new AbortController();
      controller.current = operation;
      const profile = await readPharmacyCatalogueMappingHead(
        start.scope,
        chosen.profile_id,
        operation.signal,
      );
      operation.signal.throwIfAborted();
      const latest = current.current;
      const key = (scope: PharmacyCatalogueMappingScope) =>
        JSON.stringify(pharmacyKey(scope, "catalogue-mapping-selection", scope.subject));
      if (
        !latest.canApply ||
        key(start.scope) !== key(latest.scope) ||
        start.contentType !== latest.contentType ||
        JSON.stringify(start.headers) !== JSON.stringify(latest.headers)
      )
        return;
      if (
        profile.id.toLowerCase() !== chosen.id.toLowerCase() ||
        profile.version !== chosen.version ||
        profile.profile_id.toLowerCase() !== chosen.profile_id.toLowerCase() ||
        profile.content_type !== chosen.content_type ||
        profile.state !== chosen.state ||
        JSON.stringify(profile.columns) !== JSON.stringify(chosen.columns)
      ) {
        setNotice("This mapping changed. Refresh saved mappings before choosing a revision.");
        return;
      }
      if (profile.state !== "active" || profile.content_type !== latest.contentType) {
        setNotice("Choose an active mapping for the current source format.");
        return;
      }
      let previous = -1;
      for (const binding of profile.columns) {
        const position = latest.headers.indexOf(binding.header);
        if (position <= previous || latest.headers.lastIndexOf(binding.header) !== position) {
          setNotice(
            "The saved headers do not match this source in the same order. Continue with explicit column mapping.",
          );
          return;
        }
        previous = position;
      }
      latest.onApply(profile);
    },
  });
  async function select(profile: PharmacyCatalogueMapping) {
    if (inFlight.current || !current.current.canApply) return;
    inFlight.current = true;
    setNotice(null);
    try {
      await mutation.mutateAsync(profile);
    } catch {
      if (!controller.current?.signal.aborted)
        setNotice(
          "The current mapping could not be verified. Refresh saved mappings and try again.",
        );
    } finally {
      inFlight.current = false;
    }
  }
  return { select, notice, busy: mutation.isPending };
}
