"use client";

import type { ComponentProps } from "react";
import { capabilityForPanel, usePermissions, useReleaseCapabilities } from "@helivanta/api";
import { Panel, RequestFailure } from "@helivanta/ui";
import { LicencePanel } from "./licence-panel";

export function LicenceSetupPanel(props: ComponentProps<typeof LicencePanel>) {
  const { tenantId, subject } = usePermissions();
  const release = useReleaseCapabilities();
  const scopeMatches =
    tenantId?.toLowerCase() === props.scope.tenantId.toLowerCase() && subject === props.subject;
  const waiting = !scopeMatches || release.isTransitioning || release.isLoading;
  const available =
    release.available("pharmacy_setup") &&
    release.available(capabilityForPanel("pharmacy.licence_setup"));
  if (!waiting && !release.error && available) return <LicencePanel {...props} />;
  return (
    <Panel className="space-y-3">
      <h3 className="font-semibold">Drug licences</h3>
      {waiting ? (
        <p role="status">Checking drug licence availability…</p>
      ) : release.error ? (
        <RequestFailure
          message="Could not check drug licence availability."
          error={release.error}
          retry={release.refresh}
        />
      ) : (
        <p role="status">Drug licence setup is not available in this workspace.</p>
      )}
    </Panel>
  );
}
