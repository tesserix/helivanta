"use client";

import { useEffect, useRef } from "react";
import {
  capabilityForPanel,
  usePermissions,
  useReleaseCapabilities,
  useOutletSetupReadiness,
  type OutletSetupScope,
} from "@helivanta/api";
import { Panel, RequestFailure, RefreshButton } from "@helivanta/ui";

export function SetupReadinessPanel({ scope }: { scope: OutletSetupScope }) {
  const { tenantId, subject } = usePermissions();
  const release = useReleaseCapabilities();
  const waiting =
    tenantId?.toLowerCase() !== scope.tenantId.toLowerCase() ||
    subject !== scope.subject ||
    release.isLoading ||
    release.isTransitioning;
  if (waiting)
    return (
      <Panel>
        <p role="status">Checking setup availability…</p>
      </Panel>
    );
  if (release.error)
    return (
      <Panel>
        <RequestFailure
          message="Setup availability could not be verified."
          error={release.error}
          retry={release.refresh}
        />
      </Panel>
    );
  if (!release.available(capabilityForPanel("pharmacy.setup_readiness")))
    return (
      <Panel>
        <p role="status">Setup evidence is not available in this workspace.</p>
      </Panel>
    );
  return (
    <CurrentSetup
      key={`${scope.tenantId}:${scope.subject}:${scope.pharmacyId}:${scope.outletId}`}
      scope={scope}
    />
  );
}

const reasons = {
  business_profile_recorded: "Business details recorded",
  business_profile_missing: "Business details still need to be recorded",
  retail_licence_in_force: "Reviewed retail licence in force",
  retail_licence_missing: "No reviewed retail licence is in force",
  professional_source_unverified: "Professional authority is not verified by this checklist.",
} as const;
const steps = {
  complete_business_profile: "Complete the pharmacy's business profile.",
  review_licence_evidence: "Record current licence evidence and obtain independent review.",
  obtain_current_professional_authority:
    "Obtain separately reviewed current professional and outlet authority before clinical work.",
  contact_setup_manager:
    "Ask an authorized pharmacy setup manager to complete the missing evidence.",
} as const;
function CurrentSetup({ scope }: { scope: OutletSetupScope }) {
  const query = useOutletSetupReadiness(scope);
  const heading = useRef<HTMLHeadingElement>(null);
  const focusOrigin = useRef<HTMLElement | null>(null);
  useEffect(() => {
    if (query.isFetching || !focusOrigin.current) return;
    const origin = focusOrigin.current;
    focusOrigin.current = null;
    if (document.activeElement === document.body)
      (origin.isConnected ? origin : heading.current)?.focus({ preventScroll: true });
  }, [query.isFetching, query.dataUpdatedAt, query.errorUpdatedAt]);
  const refresh = () => {
    focusOrigin.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    void query.refetch();
  };
  return (
    <Panel className="space-y-3" aria-label="Outlet setup evidence" aria-busy={query.isFetching}>
      <h3 ref={heading} tabIndex={-1} className="font-semibold">
        Outlet setup evidence
      </h3>
      <p>
        This checklist does not authorize receiving, dispensing or sales. Each action checks current
        access and its own required evidence.
      </p>
      {query.isPending || query.isFetching ? (
        <p role="status">
          {query.isPending
            ? "Loading current setup evidence…"
            : "Refreshing current setup evidence…"}
        </p>
      ) : query.isError ? (
        <RequestFailure
          message="Current setup evidence could not be verified."
          error={query.error}
          retry={refresh}
        />
      ) : (
        <>
          <ul className="space-y-2">
            {query.data.checks.map((check) => (
              <li key={check.code}>
                {reasons[check.reason]}{" "}
                <span className="text-sm text-muted-foreground">
                  (
                  {
                    { ready: "Recorded", blocked: "Action needed", unknown: "Not verified" }[
                      check.status
                    ]
                  }
                  )
                </span>
              </li>
            ))}
          </ul>
          <h4 className="font-semibold">Next steps</h4>
          <ol className="list-inside list-decimal space-y-2">
            {query.data.next_steps.map((step) => (
              <li key={step}>{steps[step]}</li>
            ))}
          </ol>
        </>
      )}
      <RefreshButton error={query.error} busy={query.isFetching} refresh={refresh}>
        Refresh setup evidence
      </RefreshButton>
    </Panel>
  );
}
