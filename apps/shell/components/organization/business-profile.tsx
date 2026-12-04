"use client";

import { useEffect, useState, type FormEvent } from "react";
import { Controller } from "react-hook-form";
import {
  ApiError,
  CustomerOrganizationProfileContract,
  useCustomerBusinessProfile,
  useSaveCustomerBusinessProfile,
  type CustomerBusinessProfileView,
  type CustomerOrganizationProfile,
} from "@helivanta/api";
import {
  Button,
  Field,
  SelectControl,
  Panel,
  RefreshButton,
  RequestFailure,
  useZodForm,
} from "@helivanta/ui";

type Kind = "hospital" | "pharmacy";
type ProfileForm = ReturnType<typeof useZodForm<typeof CustomerOrganizationProfileContract>>;

const emptyAddress = {
  line1: "",
  line2: "",
  city: "",
  district: "",
  postalCode: "",
  countryCode: "IN" as const,
};
const emptyProfile = {
  contact: { phone: "", email: "" },
  headOffice: { ...emptyAddress },
  mainBranch: { name: "Main branch", address: { ...emptyAddress } },
};
// The owner contract decides validity; these are the approved words for its
// refusals. line2 is optional, so its only refusals are the contract's own.
const fieldMessages: Record<string, string> = {
  phone: "Enter the phone number with its country code, for example +919876543210.",
  email: "Enter a valid email address.",
  line1: "Enter address line 1.",
  city: "Enter the city.",
  district: "Enter the district.",
  postalCode: "Enter a 6-digit PIN code.",
  name: "Enter the main branch name.",
};
// Stored values carry no surrounding spaces, so an accidental one is not an error.
const trimmed = { setValueAs: (value: string) => value.trim() };
const inputClass = "h-10 rounded-md border bg-background px-3";

function sameAddress(profile: CustomerOrganizationProfile) {
  return JSON.stringify(profile.headOffice) === JSON.stringify(profile.mainBranch.address);
}

export function BusinessProfilePanel({
  tenantId,
  kind,
  resourceId,
  defaultOpen = false,
}: {
  tenantId: string;
  kind: Kind;
  resourceId: string;
  // Opened on the details page and the "See all" lists (#1767, #1938), so the form is in view at once.
  defaultOpen?: boolean;
}) {
  const [open, setOpen] = useState(defaultOpen);
  const [editing, setEditing] = useState(false);
  // Fetched only once opened: each read is a deliberate, audited disclosure.
  const profile = useCustomerBusinessProfile(tenantId, kind, resourceId, open);
  return (
    <Panel aria-label="Organisation contact and addresses" className="mb-6 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-lg font-semibold">Organisation details</h2>
        <Button
          type="button"
          variant="outline"
          aria-expanded={open}
          onClick={() => setOpen((value) => !value)}
        >
          {open ? "Hide contact and addresses" : "View contact and addresses"}
        </Button>
      </div>
      {open &&
        (profile.isPending ? (
          <p role="status">Loading organisation details…</p>
        ) : profile.error || !profile.data ? (
          <RequestFailure
            message="Could not load organisation details."
            retry={profile.refetch}
            error={profile.error}
          />
        ) : profile.data.profile && !editing ? (
          <div className="space-y-4">
            <ProfileDetails profile={profile.data.profile} />
            <Button type="button" variant="outline" onClick={() => setEditing(true)}>
              Edit details
            </Button>
          </div>
        ) : (
          <div className="space-y-4">
            {!profile.data.profile && (
              <p>Add your organisation&apos;s contact details and addresses.</p>
            )}
            <ProfileEditor
              key={profile.data.version}
              tenantId={tenantId}
              kind={kind}
              resourceId={resourceId}
              view={profile.data}
              onSaved={() => setEditing(false)}
              onCancel={profile.data.profile ? () => setEditing(false) : undefined}
              refresh={async () => {
                setEditing(false);
                await profile.refetch();
              }}
            />
          </div>
        ))}
    </Panel>
  );
}

function ProfileEditor({
  tenantId,
  kind,
  resourceId,
  view,
  onSaved,
  onCancel,
  refresh,
}: {
  tenantId: string;
  kind: Kind;
  resourceId: string;
  view: CustomerBusinessProfileView;
  onSaved: () => void;
  onCancel?: () => void;
  refresh: () => Promise<void>;
}) {
  const initial = view.profile ?? emptyProfile;
  const [same, setSame] = useState(() => (view.profile ? sameAddress(view.profile) : true));
  const form = useZodForm(CustomerOrganizationProfileContract, initial);
  const save = useSaveCustomerBusinessProfile(tenantId, kind, resourceId);
  // A stale version is someone else's newer save: offer it, never overwrite it. A changed
  // account or workspace (session_changed, workspace_changed) is also a 409 but no conflict.
  const conflict =
    save.error instanceof ApiError && save.error.status === 409 && save.error.code === "conflict";
  const errors = form.formState.errors;
  // The form opens on request (the details page, "Edit details" or the toggle), so the
  // first field takes focus, which also scrolls it into view (#1938).
  const { setFocus } = form;
  useEffect(() => setFocus("contact.phone"), [setFocus]);
  function submit(event: FormEvent<HTMLFormElement>) {
    if (same) form.setValue("mainBranch.address", { ...form.getValues("headOffice") });
    void form.handleSubmit((profile) =>
      save.mutate({ profile, expectedVersion: view.version }, { onSuccess: onSaved }),
    )(event);
  }
  return (
    <form noValidate onSubmit={submit} className="space-y-5">
      <fieldset className="space-y-4">
        <legend className="text-base font-semibold">Organisation contact</legend>
        <Field
          id="business-profile-phone"
          label="Organisation phone"
          error={errors.contact?.phone && fieldMessages.phone}
        >
          <input
            className={inputClass}
            id="business-profile-phone"
            type="tel"
            autoComplete="section-business tel"
            placeholder="+919876543210"
            {...form.register("contact.phone", trimmed)}
          />
        </Field>
        <p className="text-xs text-muted-foreground">
          Include the country code, for example +91 followed by the phone number.
        </p>
        <Field
          id="business-profile-email"
          label="Organisation email"
          error={errors.contact?.email && fieldMessages.email}
        >
          <input
            className={inputClass}
            id="business-profile-email"
            type="text"
            inputMode="email"
            autoComplete="section-business email"
            {...form.register("contact.email", trimmed)}
          />
        </Field>
      </fieldset>
      <AddressFields form={form} prefix="headOffice" label="Head office" />
      <fieldset className="space-y-4">
        <legend className="text-base font-semibold">Main branch</legend>
        <Field
          id="business-profile-branch-name"
          label="Main branch name"
          error={errors.mainBranch?.name && fieldMessages.name}
        >
          <input
            className={inputClass}
            id="business-profile-branch-name"
            {...form.register("mainBranch.name", trimmed)}
          />
        </Field>
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={same}
            onChange={(event) => setSame(event.target.checked)}
          />
          Main branch uses the head office address
        </label>
        {!same && <AddressFields form={form} prefix="mainBranch.address" label="Main branch" />}
      </fieldset>
      {conflict ? (
        <div role="alert" className="space-y-3 text-sm">
          <p>Someone else changed these details. Reload to see the latest version.</p>
          {/* The editor shows only after a successful read, so there is no read error here. */}
          <RefreshButton refresh={refresh} error={null}>
            Reload details
          </RefreshButton>
        </div>
      ) : (
        save.error && (
          <p role="alert" className="text-sm text-destructive">
            We could not save the details. Try again.
          </p>
        )
      )}
      <div className="flex flex-wrap gap-3">
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? "Saving…" : "Save details"}
        </Button>
        {onCancel && (
          <Button type="button" variant="outline" disabled={save.isPending} onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
    </form>
  );
}

function AddressFields({
  form,
  prefix,
  label,
}: {
  form: ProfileForm;
  prefix: "headOffice" | "mainBranch.address";
  label: "Head office" | "Main branch";
}) {
  const fields = [
    ["line1", "address line 1", "address-line1"],
    ["line2", "address line 2 (optional)", "address-line2"],
    ["city", "city", "address-level2"],
    ["district", "district", "address-level3"],
    ["postalCode", "PIN code", "postal-code"],
  ] as const;
  return (
    <fieldset className="space-y-4">
      <legend className="text-base font-semibold">{label} address</legend>
      {fields.map(([field, text, autocomplete]) => {
        const name = `${prefix}.${field}` as const;
        const id = `business-profile-${prefix.replaceAll(".", "-")}-${field}`;
        const error = form.getFieldState(name, form.formState).error;
        return (
          <Field
            key={field}
            id={id}
            label={`${label} ${text}`}
            error={error && (fieldMessages[field] ?? error.message)}
          >
            <input
              className={inputClass}
              id={id}
              autoComplete={autocomplete}
              inputMode={field === "postalCode" ? "numeric" : "text"}
              {...form.register(name, trimmed)}
            />
          </Field>
        );
      })}
      <Controller
        control={form.control}
        name={`${prefix}.stateCode`}
        render={({ field, fieldState }) => {
          const id = `business-profile-${prefix.replaceAll(".", "-")}-state`;
          return (
            <Field
              id={id}
              label={label === "Head office" ? "State" : "Main branch state"}
              error={fieldState.error && `Select the ${label.toLowerCase()} state.`}
            >
              <SelectControl
                id={id}
                name={field.name}
                ref={field.ref}
                value={field.value ?? ""}
                onValueChange={field.onChange}
                onBlur={field.onBlur}
                placeholder="Select a state"
                options={[
                  { value: "MH", label: "Maharashtra" },
                  { value: "OD", label: "Odisha" },
                ]}
              />
            </Field>
          );
        }}
      />
      <p className="text-sm text-muted-foreground">Country: India</p>
    </fieldset>
  );
}

function ProfileDetails({ profile }: { profile: CustomerOrganizationProfile }) {
  return (
    <div className="grid gap-5 text-sm sm:grid-cols-2">
      <div>
        <h3 className="mb-2 font-semibold">Organisation contact</h3>
        <p>{profile.contact.phone}</p>
        <p className="break-all">{profile.contact.email}</p>
      </div>
      <div>
        <h3 className="mb-2 font-semibold">Head office</h3>
        <BusinessAddress address={profile.headOffice} />
      </div>
      <div>
        <h3 className="mb-2 font-semibold">{profile.mainBranch.name}</h3>
        <BusinessAddress address={profile.mainBranch.address} />
      </div>
    </div>
  );
}

function BusinessAddress({ address }: { address: CustomerOrganizationProfile["headOffice"] }) {
  return (
    <address className="not-italic">
      <p>{address.line1}</p>
      {address.line2 && <p>{address.line2}</p>}
      <p>
        {address.city}, {address.district}
      </p>
      <p>
        {{ MH: "Maharashtra", OD: "Odisha" }[address.stateCode]} {address.postalCode}
      </p>
      <p>India</p>
    </address>
  );
}
