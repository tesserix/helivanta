"use client";
import { z } from "zod";
import { useState, useEffect, useRef, type ReactNode } from "react";
import { useSearchParams } from "next/navigation";
import { Button } from "@tesserix/web";
import {
  apiFetch,
  ApiError,
  withStaffIntakeScope,
  staffIntakeScopeKey,
  useStaffIntakeScopes,
  type HrIntakeScope,
  enrollmentRequestOptions,
  isEnrollmentAccessChanged,
  type EnrollmentRequestScope,
  type PermissionsResponse,
  useApiQuery,
  useReleaseCapabilities,
  capabilityForPanel,
  useApiMutation,
  type Hospital,
  type Staff,
  type Page,
} from "@helivanta/api";
import {
  Field,
  firstError,
  isRefusal,
  PageHeading,
  Panel,
  RefreshButton,
  RequestFailure,
  SelectControl,
  StaffDirectory,
  useZodForm,
  useConfirmLeave,
  controlClass,
} from "@helivanta/ui";
import { BusinessProfilePanel } from "@/components/organization/business-profile";
import { EnrollmentEditor } from "./enrollment-editor";
import { StaffDirectoryEditor } from "./directory-editor";
import { StaffDocumentPanel } from "./document-panel";
import { StaffCredentialPanel } from "./credential-panel";
import { StaffIdentitySourcePanel } from "./identity-source-panel";
import { StaffEmploymentPeriods } from "./employment-periods-panel";
import { StaffPostingDraftPanel } from "./posting-drafts-panel";
import { StaffLoginLinkPanel } from "./login-link-panel";

export default function Workforce() {
  const [attempt, setAttempt] = useState(0);
  return <WorkforceAccount key={attempt} onRestart={() => setAttempt((v) => v + 1)} />;
}

function WorkforceAccount({ onRestart }: { onRestart: () => void }) {
  const [nonce] = useState(() => crypto.randomUUID());
  const [changed, setChanged] = useState(false);
  const identity = useApiQuery<PermissionsResponse>(
    ["workforce", "profile-workspace", nonce],
    "/iam/me/permissions",
    { gcTime: 0, refetchOnWindowFocus: false, request: { cache: "no-store" } },
  );
  if (changed)
    return (
      <Panel role="alert" className="space-y-4">
        <p>
          Your account or workspace changed, or access to this Staff record is no longer available.
          Reopen the Staff workspace to verify your access.
        </p>
        <Button onClick={onRestart}>Reload Staff workspace</Button>
      </Panel>
    );
  if (identity.isPending) return <p role="status">Checking Staff workspace…</p>;
  if (
    identity.isError ||
    typeof identity.data?.tenant_id !== "string" ||
    !identity.data.tenant_id ||
    typeof identity.data.subject !== "string" ||
    !identity.data.subject ||
    !Array.isArray(identity.data.data)
  )
    return (
      <RequestFailure
        message="Could not verify your Staff workspace. No protected record has been opened."
        retry={identity.refetch}
        // A malformed answer has no error, so it keeps the retry.
        error={identity.error}
      />
    );
  const scope = { tenantId: identity.data.tenant_id, subject: identity.data.subject };
  return (
    <WorkforceWorkspace
      key={`${scope.tenantId}:${scope.subject}`}
      scope={scope}
      permissions={identity.data.data}
      onContextChanged={() => setChanged(true)}
    />
  );
}

type WorkspaceProps = {
  scope: EnrollmentRequestScope;
  permissions: string[];
  onContextChanged: () => void;
};

type HospitalChoice =
  | { key: string; kind: "legacy"; hospital: Hospital }
  | {
      key: string;
      kind: "intake";
      hospital: Pick<Hospital, "id" | "name">;
      capabilities: HrIntakeScope;
    };

function listQuery(values: Record<string, string>) {
  const query = new URLSearchParams(values).toString();
  return query ? `?${query}` : "";
}

function WorkforceWorkspace({ scope, permissions, onContextChanged }: WorkspaceProps) {
  const confirmLeave = useConfirmLeave();
  // The dashboard's "See all" lists only the hospitals still missing organisation details (#1767).
  const missingDetails = useSearchParams()?.get("business_profile") === "missing";
  const [cursor, setCursor] = useState<string | null>(null);
  const [intakeCursor, setIntakeCursor] = useState<string | null>(null);
  const hospitals = useApiQuery<Page<Hospital>>(
    ["workforce", "hospitals", scope.tenantId, scope.subject, missingDetails, cursor],
    `/workforce/hospitals${listQuery({
      ...(missingDetails ? { business_profile: "missing" } : {}),
      ...(cursor ? { cursor } : {}),
    })}`,
    { gcTime: 0, request: enrollmentRequestOptions(scope) },
  );
  const intake = useStaffIntakeScopes(scope, intakeCursor);
  useEffect(() => {
    const error = intake.error;
    const intakeAccountChanged =
      error instanceof ApiError &&
      ([401, 403].includes(error.status) ||
        (error.status === 409 && ["session_changed", "workspace_changed"].includes(error.code)));
    if (isEnrollmentAccessChanged(hospitals.error) || intakeAccountChanged) onContextChanged();
  }, [hospitals.error, intake.error, onContextChanged]);
  const choices: HospitalChoice[] = [
    ...(hospitals.data?.data ?? []).map((hospital): HospitalChoice => ({
      key: hospital.id,
      kind: "legacy",
      hospital,
    })),
    // Onboarding hospitals the server now hides (404) don't stay selectable (#1595);
    // its other refusals already replace the workspace through onContextChanged.
    ...(isRefusal(intake.error) || missingDetails ? [] : (intake.data?.data ?? [])).map(
      (capabilities): HospitalChoice => ({
        key: `hr-intake:${capabilities.hospital_id}`,
        kind: "intake",
        hospital: { id: capabilities.hospital_id, name: capabilities.name },
        capabilities,
      }),
    ),
  ];
  const pending = hospitals.isPending || intake.isPending;
  const canAddHospital = permissions.includes("workforce.hospital.manage");
  const accessError = firstError(hospitals.error, intake.error);
  const retryAccess = () => {
    void hospitals.refetch();
    void intake.refetch();
  };
  return (
    <>
      <PageHeading description="Enrol, edit and find the staff of each hospital." />
      {pending ? (
        <p role="status">Loading hospitals…</p>
      ) : choices.length > 0 ? (
        <>
          {(hospitals.isError || intake.isError) && (
            <p className="mb-4 text-sm text-muted-foreground">
              Additional hospital access could not be verified.{" "}
              <RefreshButton variant="ghost" refresh={retryAccess} error={accessError}>
                Retry hospital access
              </RefreshButton>
            </p>
          )}
          <HospitalStaffWorkspace
            key={`${cursor ?? "first"}:${intakeCursor ?? "first"}`}
            choices={choices}
            canAddHospital={canAddHospital}
            scope={scope}
            permissions={permissions}
            onContextChanged={onContextChanged}
          />
        </>
      ) : (
        <>
          <HospitalBar canAdd={canAddHospital} />
          {hospitals.isError || intake.isError ? (
            <RequestFailure
              message={
                hospitals.isError
                  ? "Could not load hospitals."
                  : "Could not verify Staff onboarding hospitals."
              }
              retry={retryAccess}
              error={accessError}
            />
          ) : (
            <Panel className="py-12 text-center">
              <h3 className="text-lg font-semibold">
                {hospitals.data?.page.has_more || intake.data?.page.has_more
                  ? "No hospital access on this page"
                  : "No hospital access yet"}
              </h3>
              <p className="mt-2 text-sm text-muted-foreground">
                {hospitals.data?.page.has_more || intake.data?.page.has_more
                  ? "Continue to check the next hospitals."
                  : "Ask your tenant administrator to grant access to a hospital before managing its staff."}
              </p>
            </Panel>
          )}
        </>
      )}
      {hospitals.data?.page.has_more && (
        <Button
          className="mt-4"
          variant="outline"
          onClick={() => confirmLeave(() => setCursor(hospitals.data?.page.next_cursor ?? null))}
        >
          More hospitals
        </Button>
      )}
      {cursor && (
        <Button
          className="ml-3 mt-4"
          variant="ghost"
          onClick={() => confirmLeave(() => setCursor(null))}
        >
          First hospitals
        </Button>
      )}
      {intake.data?.page.has_more && (
        <Button
          className="ml-3 mt-4"
          variant="outline"
          onClick={() => confirmLeave(() => setIntakeCursor(intake.data?.page.next_cursor ?? null))}
        >
          More onboarding hospitals
        </Button>
      )}
      {intakeCursor && (
        <Button
          className="ml-3 mt-4"
          variant="ghost"
          onClick={() => confirmLeave(() => setIntakeCursor(null))}
        >
          First onboarding hospitals
        </Button>
      )}
    </>
  );
}

function HospitalStaffWorkspace({
  choices,
  scope,
  permissions,
  onContextChanged,
  canAddHospital,
}: WorkspaceProps & { choices: HospitalChoice[]; canAddHospital: boolean }) {
  const confirmLeave = useConfirmLeave();
  const params = useSearchParams();
  // A dashboard link names its hospital; an address naming one the viewer
  // cannot choose falls back to the first choice and grants nothing (#1767).
  const [selected, setSelected] = useState(() => {
    const addressed = params?.get("hospital");
    return (
      choices.find((item) => item.kind === "legacy" && item.key === addressed)?.key ??
      choices[0]!.key
    );
  });
  const choice = choices.find((item) => item.key === selected);
  useEffect(() => {
    if (!choice) onContextChanged();
  }, [choice, onContextChanged]);
  if (!choice)
    return (
      <p role="alert">
        The selected hospital access is no longer available. Reload Staff to verify your access.
      </p>
    );
  const requestScope = choice.kind === "intake" ? { ...scope, hrIntake: true } : scope;
  return (
    <>
      <HospitalBar canAdd={canAddHospital}>
        <div className="w-full max-w-sm sm:w-80">
          <Field id="workforce-hospital" label="Hospital">
            <SelectControl
              id="workforce-hospital"
              value={choice.key}
              onValueChange={(next) => confirmLeave(() => setSelected(next))}
              options={choices.map((item) => ({
                value: item.key,
                label:
                  item.kind === "intake"
                    ? `${item.hospital.name} · Staff onboarding`
                    : item.hospital.name,
              }))}
            />
          </Field>
        </div>
      </HospitalBar>
      <Directory
        key={choice.key}
        choice={choice}
        scope={requestScope}
        permissions={permissions}
        onContextChanged={onContextChanged}
      />
    </>
  );
}
function Directory({
  choice,
  scope,
  permissions,
  onContextChanged,
}: { choice: HospitalChoice } & WorkspaceProps) {
  const hospital = choice.hospital;
  const params = useSearchParams();
  const confirmLeave = useConfirmLeave();
  const can = (permission: string) => permissions.includes(permission);
  const opener = useRef<HTMLButtonElement>(null);
  const [cursor, setCursor] = useState<string | null>(null);
  const [editing, setEditing] = useState<Staff | "new" | null>(null);
  const [documentStaff, setDocumentStaff] = useState<Staff | null>(null);
  const [credentialStaff, setCredentialStaff] = useState<Staff | null>(null);
  const [identityStaff, setIdentityStaff] = useState<Staff | null>(null);
  const [employmentStaff, setEmploymentStaff] = useState<Staff | null>(null);
  const [postingStaff, setPostingStaff] = useState<Staff | null>(null);
  const [linkStaff, setLinkStaff] = useState<Staff | null>(null);
  useEffect(() => {
    if (!editing) opener.current?.focus();
  }, [editing]);
  const path = `/workforce/hospitals/${hospital.id}/staff`;
  const query = useApiQuery<Page<Staff>>(
    [
      "workforce",
      "staff",
      hospital.id,
      scope.tenantId,
      scope.subject,
      staffIntakeScopeKey(scope),
      cursor,
    ],
    withStaffIntakeScope(`${path}${cursor ? `?cursor=${encodeURIComponent(cursor)}` : ""}`, scope),
    { gcTime: 0, request: enrollmentRequestOptions(scope) },
  );
  useEffect(() => {
    if (isEnrollmentAccessChanged(query.error)) onContextChanged();
  }, [query.error, onContextChanged]);
  const release = useReleaseCapabilities();
  const postingReleased = release.available(capabilityForPanel("staff.posting_drafts"));
  const manager = choice.kind === "legacy" && choice.hospital.access_level === "manager";
  const canPrepare =
    choice.kind === "intake"
      ? choice.capabilities.can_prepare_staff
      : manager && can("workforce.enrollment.manage");
  const canDocuments =
    choice.kind === "intake"
      ? choice.capabilities.can_manage_staff_documents
      : manager && can("workforce.documents.manage");
  const writable = manager || canPrepare;
  return (
    <>
      {manager && can("workforce.hospital.manage") && (
        <BusinessProfilePanel
          tenantId={scope.tenantId}
          kind="hospital"
          resourceId={hospital.id}
          // "See all" lists only hospitals missing details; the dashboard prompt has its own page (#1938).
          defaultOpen={params?.get("business_profile") === "missing"}
        />
      )}
      <StaffDirectory
        title={hospital.name}
        description={`${writable ? "Manage staff records" : "Read-only access"} · Hospital-specific directory`}
        emptyDescription={
          writable
            ? "Add your first staff member to get started."
            : "No staff records have been added to this hospital."
        }
        scopeDescription="Showing data from this hospital only"
        rows={query.data?.data ?? []}
        isPending={query.isPending}
        isError={query.isError}
        error={query.error}
        retry={() => query.refetch()}
        onFirstPage={cursor ? () => setCursor(null) : undefined}
        onNextPage={
          query.data?.page.has_more && query.data.page.next_cursor
            ? () => setCursor(query.data.page.next_cursor)
            : undefined
        }
        headerActions={
          writable && (
            <Button
              onClick={(event) => {
                const button = event.currentTarget;
                confirmLeave(() => {
                  opener.current = button;
                  setDocumentStaff(null);
                  setCredentialStaff(null);
                  setLinkStaff(null);
                  setIdentityStaff(null);
                  setEmploymentStaff(null);
                  setPostingStaff(null);
                  setEditing("new");
                });
              }}
            >
              Add staff
            </Button>
          )
        }
        rowActions={(row) => (
          <>
            {choice.kind === "legacy" && (
              <Button
                variant="ghost"
                size="sm"
                aria-label={`Identity details for ${row.display_name}`}
                onClick={(event) => {
                  const button = event.currentTarget;
                  confirmLeave(() => {
                    opener.current = button;
                    setEditing(null);
                    setDocumentStaff(null);
                    setCredentialStaff(null);
                    setLinkStaff(null);
                    setIdentityStaff(row);
                    setEmploymentStaff(null);
                    setPostingStaff(null);
                  });
                }}
              >
                Identity details
              </Button>
            )}
            {postingReleased && choice.kind === "legacy" && can("workforce.posting.prepare") && (
              <Button
                variant="ghost"
                size="sm"
                aria-label={`Posting preparation for ${row.display_name}`}
                onClick={(event) => {
                  const button = event.currentTarget;
                  confirmLeave(() => {
                    opener.current = button;
                    setEditing(null);
                    setDocumentStaff(null);
                    setCredentialStaff(null);
                    setLinkStaff(null);
                    setIdentityStaff(null);
                    setEmploymentStaff(null);
                    setPostingStaff(row);
                  });
                }}
              >
                Posting preparation
              </Button>
            )}
            {canPrepare && (
              <Button
                variant="ghost"
                size="sm"
                aria-label={`Employment terms for ${row.display_name}`}
                onClick={(event) => {
                  const button = event.currentTarget;
                  confirmLeave(() => {
                    opener.current = button;
                    setEditing(null);
                    setDocumentStaff(null);
                    setCredentialStaff(null);
                    setLinkStaff(null);
                    setIdentityStaff(null);
                    setEmploymentStaff(row);
                    setPostingStaff(null);
                  });
                }}
              >
                Employment terms
              </Button>
            )}
            {writable && (
              <>
                {writable && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={(event) => {
                      const button = event.currentTarget;
                      confirmLeave(() => {
                        opener.current = button;
                        setDocumentStaff(null);
                        setCredentialStaff(null);
                        setLinkStaff(null);
                        setIdentityStaff(null);
                        setEmploymentStaff(null);
                        setPostingStaff(null);
                        setEditing(row);
                      });
                    }}
                    aria-label={`Edit ${row.display_name}`}
                  >
                    Edit
                  </Button>
                )}
                {canDocuments && (
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Documents for ${row.display_name}`}
                    onClick={() =>
                      confirmLeave(() => {
                        setEditing(null);
                        setCredentialStaff(null);
                        setLinkStaff(null);
                        setIdentityStaff(null);
                        setEmploymentStaff(null);
                        setPostingStaff(null);
                        setDocumentStaff(row);
                      })
                    }
                  >
                    Documents
                  </Button>
                )}
                {manager &&
                  (can("workforce.login_links.manage") || can("workforce.login_links.review")) && (
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={`Sign-in access for ${row.display_name}`}
                      onClick={() =>
                        confirmLeave(() => {
                          setEditing(null);
                          setDocumentStaff(null);
                          setCredentialStaff(null);
                          setIdentityStaff(null);
                          setEmploymentStaff(null);
                          setPostingStaff(null);
                          setLinkStaff(row);
                        })
                      }
                    >
                      Sign-in access
                    </Button>
                  )}
                {manager && can("workforce.enrollment.manage") && (
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={`Credentials for ${row.display_name}`}
                    onClick={() =>
                      confirmLeave(() => {
                        setEditing(null);
                        setDocumentStaff(null);
                        setIdentityStaff(null);
                        setEmploymentStaff(null);
                        setPostingStaff(null);
                        setCredentialStaff(row);
                        setLinkStaff(null);
                      })
                    }
                  >
                    Credentials
                  </Button>
                )}
              </>
            )}
          </>
        )}
      />
      {postingReleased &&
        postingStaff &&
        choice.kind === "legacy" &&
        can("workforce.posting.prepare") && (
          <StaffPostingDraftPanel
            key={`${scope.tenantId}:${scope.subject}:${hospital.id}:${postingStaff.id}`}
            scope={{ ...scope, hospitalId: hospital.id, staffId: postingStaff.id }}
            staffLabel={`${postingStaff.display_name} · ${postingStaff.employee_code}`}
            canManage={manager}
            onContextChanged={onContextChanged}
            onClose={() => {
              setPostingStaff(null);
              opener.current?.focus();
            }}
          />
        )}
      {employmentStaff && canPrepare && (
        <StaffEmploymentPeriods
          canManageDocuments={canDocuments}
          staffLabel={`${employmentStaff.display_name} · ${employmentStaff.employee_code}`}
          key={employmentStaff.id}
          scope={{ ...scope, hospitalId: hospital.id, staffId: employmentStaff.id }}
          onContextChanged={onContextChanged}
          onClose={() => setEmploymentStaff(null)}
        />
      )}
      {identityStaff && (
        <StaffIdentitySourcePanel
          hospitalId={hospital.id}
          staffId={identityStaff.id}
          onClose={() => {
            setIdentityStaff(null);
            setEmploymentStaff(null);
            setPostingStaff(null);
            opener.current?.focus();
          }}
        />
      )}
      {linkStaff &&
        choice.kind === "legacy" &&
        manager &&
        (can("workforce.login_links.manage") || can("workforce.login_links.review")) && (
          <StaffLoginLinkPanel
            hospital={choice.hospital}
            staff={linkStaff}
            onClose={() => setLinkStaff(null)}
          />
        )}
      {documentStaff && canDocuments && (
        <StaffDocumentPanel
          scope={scope}
          onContextChanged={onContextChanged}
          key={documentStaff.id}
          hospital={hospital}
          staff={documentStaff}
          onClose={() => setDocumentStaff(null)}
        />
      )}
      {credentialStaff &&
        choice.kind === "legacy" &&
        manager &&
        can("workforce.enrollment.manage") && (
          <StaffCredentialPanel
            account={scope}
            key={credentialStaff.id}
            scope={{ hospitalId: choice.hospital.id, staffId: credentialStaff.id }}
            ownerName={choice.hospital.name}
            staff={credentialStaff}
            onClose={() => setCredentialStaff(null)}
          />
        )}
      {editing && canPrepare ? (
        <EnrollmentEditor
          key={editing === "new" ? "new" : editing.id}
          hospital={hospital}
          scope={scope}
          onContextChanged={onContextChanged}
          staff={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      ) : (
        editing &&
        writable &&
        choice.kind === "legacy" && (
          <StaffDirectoryEditor
            key={editing === "new" ? "new" : editing.id}
            hospital={choice.hospital}
            onReloadDirectory={() => void query.refetch()}
            scope={scope}
            onContextChanged={onContextChanged}
            staff={editing === "new" ? undefined : editing}
            onClose={() => setEditing(null)}
          />
        )
      )}
    </>
  );
}
const hospitalSchema = z.object({
  name: z.string().trim().min(1, "Enter a hospital name.").max(150),
  grant: z.literal(true, { error: "Confirm your hospital access grant." }),
});
// #1938: adding a hospital is asked for, never the first form on the page, so it
// cannot be mistaken for the details of the hospital already chosen.
function HospitalBar({ canAdd, children }: { canAdd: boolean; children?: ReactNode }) {
  const [adding, setAdding] = useState(false);
  if (!canAdd && !children) return null;
  return (
    <>
      <div className="mb-6 flex flex-wrap items-end justify-end gap-3">
        {children}
        {canAdd && (
          <Button variant="outline" aria-expanded={adding} onClick={() => setAdding((v) => !v)}>
            Add hospital
          </Button>
        )}
      </div>
      {canAdd && adding && <HospitalSetup onCreated={() => setAdding(false)} />}
    </>
  );
}

function HospitalSetup({ onCreated }: { onCreated: () => void }) {
  const confirmLeave = useConfirmLeave();
  const [id, setId] = useState(() => crypto.randomUUID());
  const identity = useApiQuery<{ subject: string }>(
    ["iam", "me", "permissions"],
    "/iam/me/permissions",
  );
  const form = useZodForm(hospitalSchema, { name: "" });
  // Opened on request, so the name field takes focus.
  const { setFocus } = form;
  useEffect(() => setFocus("name"), [setFocus]);
  const save = useApiMutation(
    async (value: z.infer<typeof hospitalSchema>) => {
      if (!identity.data?.subject)
        throw new Error("Your account could not be verified. Reload and try again.");
      await apiFetch(`/workforce/hospitals/${id}`, {
        method: "PUT",
        body: JSON.stringify({ name: value.name }),
      });
      return apiFetch(
        `/workforce/hospitals/${id}/access/${encodeURIComponent(identity.data.subject)}`,
        { method: "PUT", body: JSON.stringify({ level: "manager" }) },
      );
    },
    {
      invalidate: [["workforce", "hospitals"]],
      suppressErrorToast: true,
      successToast: "Hospital created with manager access",
      onSuccess: () => {
        form.reset();
        setId(crypto.randomUUID());
        onCreated();
      },
    },
  );
  return (
    <Panel aria-label="Add hospital" className="mb-6">
      <form
        noValidate
        onSubmit={form.handleSubmit((value) => confirmLeave(() => save.mutate(value)))}
        className="max-w-lg space-y-4"
      >
        <Field id="hospital-name" label="Hospital name" error={form.formState.errors.name?.message}>
          <input id="hospital-name" className={controlClass} {...form.register("name")} />
        </Field>
        <label className="flex items-start gap-3 text-sm">
          <input type="checkbox" className="mt-1" {...form.register("grant")} />
          Grant me staff manager access to this hospital
        </label>
        {form.formState.errors.grant && (
          <p role="alert" className="text-sm text-destructive">
            {form.formState.errors.grant.message}
          </p>
        )}
        {save.isError && (
          <p role="alert" className="text-sm text-destructive">
            {save.error.message} Your hospital setup can be retried safely.
          </p>
        )}
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? "Creating…" : "Create hospital"}
        </Button>
      </form>
    </Panel>
  );
}
