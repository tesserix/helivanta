"use client";
import { useState } from "react";
import { z } from "zod";
import { Button, Input } from "@tesserix/web";
import {
  apiFetch,
  countryConfiguration,
  countryProfile,
  useApiMutation,
  useApiPagedQuery,
  usePagedQuery,
  listStaffHospitalsPage,
  usePermissions,
  newPharmacyId,
  pharmacyOrganizationInputSchema,
  pharmacyOutletInputSchema,
  pharmacyAffiliationInputSchema,
  type PharmacyOrganization,
  type PharmacyHospitalAffiliation,
  type Hospital,
} from "@helivanta/api";
import {
  Field,
  FormSelectField,
  LoadMore,
  Panel,
  RequestFailure,
  SelectControl,
  useZodForm,
} from "@helivanta/ui";
import { useReportState, type FormState } from "@/lib/use-list-detail";
import { AffiliationVerification } from "./affiliation-verification";
import { PharmacyEmployer } from "./pharmacy-employer";
export function PharmacyRegistrySetup({
  tenantId,
  pharmacy,
  onRegistered,
}: {
  tenantId: string;
  pharmacy?: PharmacyOrganization;
  onRegistered?: (id: string) => void;
}) {
  const { can } = usePermissions();
  return (
    <Panel aria-labelledby="pharmacy-registry" className="mt-6">
      <h3 id="pharmacy-registry" className="font-semibold">
        Pharmacies and outlets
      </h3>
      <p className="mt-1 text-sm leading-6 text-muted-foreground">
        Register independent, chain or hospital-owned pharmacies without a mandatory hospital. Each
        outlet needs its own access grant and regulatory review.
      </p>
      {/* Outlets register in the Outlets & access pane, beside their list (#1303 E6). */}
      <div className="mt-6 max-w-2xl">
        <OrganizationForm tenantId={tenantId} onRegistered={onRegistered} />
      </div>
      {pharmacy && (
        <PharmacyEmployer
          key={`employer:${pharmacy.id}`}
          tenantId={tenantId}
          pharmacy={pharmacy}
          canManage={can("workforce.hospital.manage")}
        />
      )}
      {pharmacy && (
        <AffiliationForm
          key={`affiliation:${pharmacy.id}`}
          tenantId={tenantId}
          pharmacy={pharmacy}
        />
      )}
    </Panel>
  );
}
function OrganizationForm({
  tenantId,
  onRegistered,
}: {
  tenantId: string;
  onRegistered?: (id: string) => void;
}) {
  const [id, setId] = useState(() => newPharmacyId());
  const form = useZodForm(pharmacyOrganizationInputSchema, {
    code: "",
    name: "",
    ownership_type: "independent",
  });
  const save = useApiMutation(
    (values: z.infer<typeof pharmacyOrganizationInputSchema>) =>
      apiFetch(`/pharmacy/pharmacies/${id}`, { method: "PUT", body: JSON.stringify(values) }),
    {
      successToast: "Pharmacy registered",
      invalidate: [["pharmacy", tenantId, "organizations"]],
      onSuccess: () => {
        onRegistered?.(id);
        setId(newPharmacyId());
        form.reset();
      },
      suppressErrorToast: true,
    },
  );
  return (
    <Panel>
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit((values) => save.mutate(values))}
      >
        <h3 className="font-semibold">Register pharmacy</h3>
        <Field
          id="organization-code"
          label="Pharmacy code"
          error={form.formState.errors.code?.message}
        >
          <Input id="organization-code" {...form.register("code")} />
        </Field>
        <Field
          id="organization-name"
          label="Pharmacy name"
          error={form.formState.errors.name?.message}
        >
          <Input id="organization-name" {...form.register("name")} />
        </Field>
        <FormSelectField
          control={form.control}
          name="ownership_type"
          id="organization-type"
          label="Ownership type"
          options={[
            { value: "independent", label: "Independent pharmacy" },
            { value: "chain", label: "Pharmacy chain" },
            { value: "hospital_owned", label: "Hospital-owned pharmacy" },
          ]}
        />
        {save.isError && (
          <p role="alert" className="text-sm text-destructive">
            {save.error.message}
          </p>
        )}
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? "Registering…" : "Register pharmacy"}
        </Button>
      </form>
    </Panel>
  );
}
export function OutletForm({
  tenantId,
  pharmacy,
  onSaved,
  onStateChange,
}: {
  tenantId: string;
  pharmacy: PharmacyOrganization;
  /** The registered outlet opens in the pane (#1303 E6). */
  onSaved?: (id: string) => void;
  onStateChange?: FormState;
}) {
  const [id, setId] = useState(() => newPharmacyId());
  const form = useZodForm(pharmacyOutletInputSchema, {
    code: "",
    name: "",
    country_code: "IN",
    timezone: "Asia/Kolkata",
  });
  const save = useApiMutation(
    (values: z.infer<typeof pharmacyOutletInputSchema>) =>
      apiFetch(`/pharmacy/pharmacies/${pharmacy.id}/outlets/${id}`, {
        method: "PUT",
        body: JSON.stringify(values),
      }),
    {
      successToast: "Outlet registered",
      invalidate: [["pharmacy", tenantId, pharmacy.id, "outlets"]],
      onSuccess: () => {
        onSaved?.(id);
        setId(newPharmacyId());
        form.reset();
      },
      suppressErrorToast: true,
    },
  );
  useReportState(onStateChange, form.formState.isDirty, save.isPending);
  return (
    <Panel>
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit((values) => save.mutate(values))}
      >
        {(
          [
            ["code", "Outlet code"],
            ["name", "Outlet name"],
          ] as const
        ).map(([name, label]) => (
          <Field
            key={name}
            id={`outlet-${name}`}
            label={label}
            error={
              form.formState.errors[name] &&
              (form.getValues(name).trim()
                ? form.formState.errors[name]?.message
                : `Enter the outlet ${name}.`)
            }
          >
            <Input id={`outlet-${name}`} {...form.register(name)} />
          </Field>
        ))}
        <Field
          id="outlet-country_code"
          label="Country"
          error={form.formState.errors.country_code?.message}
        >
          <SelectControl
            id="outlet-country_code"
            value={form.watch("country_code")}
            onValueChange={(value) => {
              const profile = countryProfile(value);
              if (profile) {
                form.setValue("country_code", profile.code, { shouldValidate: true });
                form.setValue("timezone", profile.timezone, { shouldValidate: true });
              }
            }}
            options={countryConfiguration.countries.map((p) => ({ value: p.code, label: p.name }))}
          />
        </Field>
        <Field
          id="outlet-timezone"
          label="IANA time zone"
          error={form.formState.errors.timezone?.message}
        >
          <Input id="outlet-timezone" {...form.register("timezone")} readOnly />
        </Field>
        <p className="text-xs leading-6 text-muted-foreground">
          {countryProfile(form.watch("country_code"))?.currency} · Country metadata requires
          regulatory review before trading.
        </p>
        {save.isError && (
          <p role="alert" className="text-sm text-destructive">
            {save.error.message}
          </p>
        )}
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? "Registering…" : "Register outlet"}
        </Button>
      </form>
    </Panel>
  );
}
function AffiliationForm({
  tenantId,
  pharmacy,
}: {
  tenantId: string;
  pharmacy: PharmacyOrganization;
}) {
  const [id, setId] = useState(() => newPharmacyId());
  const form = useZodForm(pharmacyAffiliationInputSchema, {
    hospital_id: "",
    relationship: pharmacy.ownership_type === "hospital_owned" ? "owner" : "serving",
  });
  const key = ["pharmacy", tenantId, pharmacy.id, "affiliations"];
  const { can, subject } = usePermissions();
  const choosingOwner =
    pharmacy.ownership_type === "hospital_owned" && form.watch("relationship") === "owner";
  const hospitals = usePagedQuery<Hospital>(
    ["pharmacy", tenantId, subject, pharmacy.id, "ownership-hospitals"],
    (cursor, signal) =>
      listStaffHospitalsPage({ tenantId, subject: subject ?? "" }, cursor, signal),
    { enabled: choosingOwner && !!subject, gcTime: 0, retry: false },
  );
  const ownerAvailable =
    !choosingOwner ||
    (!hospitals.isError &&
      !hospitals.isPending &&
      hospitals.items.some((hospital) => hospital.id === form.watch("hospital_id")));
  const links = useApiPagedQuery<PharmacyHospitalAffiliation>(
    key,
    `/pharmacy/pharmacies/${pharmacy.id}/hospital-affiliations`,
  );
  const save = useApiMutation(
    (values: z.infer<typeof pharmacyAffiliationInputSchema>) =>
      apiFetch(`/pharmacy/pharmacies/${pharmacy.id}/hospital-affiliations/${id}`, {
        method: "PUT",
        headers: { "X-Helivanta-Expected-Tenant": tenantId },
        body: JSON.stringify(values),
      }),
    {
      successToast: "Hospital affiliation declared",
      invalidate: [key],
      onSuccess: () => {
        setId(newPharmacyId());
        form.reset();
      },
      suppressErrorToast: true,
    },
  );
  return (
    <Panel className="mt-6">
      <h3 className="font-semibold">
        {pharmacy.ownership_type === "hospital_owned"
          ? "Owning hospital and affiliations"
          : "Optional hospital affiliations"}
      </h3>
      <p className="mt-2 text-sm leading-6 text-muted-foreground">
        {choosingOwner
          ? "Choose the owning hospital from your hospital directory. "
          : "Use the canonical hospital reference supplied during onboarding. "}
        A declared link grants nothing until that hospital verifies it, and the hospital can revoke
        it at any time.
      </p>
      <form
        noValidate
        className="mt-4 grid items-end gap-4 sm:grid-cols-2 lg:grid-cols-3"
        onSubmit={form.handleSubmit((values) => {
          if (ownerAvailable) save.mutate(values);
        })}
      >
        {choosingOwner ? (
          <div className="space-y-3">
            {hospitals.isError ? (
              <RequestFailure
                message="Could not load your hospitals."
                error={hospitals.error}
                retry={hospitals.retry}
              />
            ) : hospitals.isPending ? (
              <p role="status">Loading your hospitals…</p>
            ) : (
              <>
                <Field
                  id="affiliation-hospital"
                  label="Owning hospital"
                  error={form.formState.errors.hospital_id?.message}
                >
                  <SelectControl
                    id="affiliation-hospital"
                    value={ownerAvailable ? form.watch("hospital_id") : ""}
                    placeholder="Choose the owning hospital"
                    onValueChange={(value) =>
                      form.setValue("hospital_id", value, {
                        shouldValidate: true,
                        shouldDirty: true,
                      })
                    }
                    options={hospitals.items.map((hospital) => ({
                      value: hospital.id,
                      label: hospital.name,
                    }))}
                  />
                </Field>
                {!hospitals.items.length && !hospitals.hasMore && (
                  <p className="text-sm text-muted-foreground">
                    Register your hospital in Staff and obtain hospital access before declaring
                    ownership.
                  </p>
                )}
              </>
            )}
            <LoadMore
              label="Load more hospitals"
              hasMore={hospitals.hasMore}
              isLoading={hospitals.isFetchingMore}
              onClick={hospitals.loadMore}
            />
          </div>
        ) : (
          <Field
            id="affiliation-hospital"
            label="Hospital reference ID"
            error={form.formState.errors.hospital_id?.message}
          >
            <Input id="affiliation-hospital" {...form.register("hospital_id")} />
          </Field>
        )}
        <FormSelectField
          control={form.control}
          name="relationship"
          id="affiliation-relationship"
          label="Relationship"
          options={[
            { value: "owner", label: "Hospital owner" },
            { value: "serving", label: "Serving hospital" },
            { value: "partner", label: "Hospital partner" },
          ]}
        />
        <Button type="submit" disabled={save.isPending || !ownerAvailable}>
          {save.isPending ? "Declaring…" : "Declare hospital affiliation"}
        </Button>
        {save.isError && (
          <p role="alert" className="text-sm text-destructive">
            {save.error.message}
          </p>
        )}
      </form>
      {links.isError ? (
        <RequestFailure
          message="Could not load hospital affiliations."
          retry={links.retry}
          error={links.error}
        />
      ) : (
        <ul className="mt-4 divide-y text-sm">
          {links.items.map((link) => (
            <li key={link.id} className="py-3">
              <AffiliationVerification
                link={link}
                directoryHospitalName={
                  !hospitals.isError && !hospitals.isPending
                    ? hospitals.items.find((hospital) => hospital.id === link.hospital_id)?.name
                    : undefined
                }
                path={`/pharmacy/pharmacies/${pharmacy.id}/hospital-affiliations/${link.id}`}
                invalidate={key}
                canManage={can("pharmacy.access.manage")}
              />
            </li>
          ))}
        </ul>
      )}
      <LoadMore
        label="Load more hospital links"
        hasMore={links.hasMore}
        isLoading={links.isFetchingMore}
        onClick={links.loadMore}
      />
    </Panel>
  );
}
