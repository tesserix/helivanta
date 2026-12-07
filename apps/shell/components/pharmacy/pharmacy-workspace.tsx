"use client";

import { Suspense, useEffect } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { z } from "zod";
import {
  ApiError,
  countryProfile,
  capabilityForPage,
  capabilityForPanel,
  useApiQuery,
  useApiPagedQuery,
  usePermissions,
  useWorkspaceContext,
  useReleaseCapabilities,
  pharmacyKey,
  pharmacyRoot,
  type PharmacyOrganization,
  type PharmacyOutlet,
  type PharmacyScope,
} from "@helivanta/api";
import {
  Field,
  GuardedLink as Link,
  LoadMore,
  PageHeading,
  Panel,
  RequestFailure,
  SelectControl,
  useConfirmLeave,
  useNavigationPending,
} from "@helivanta/ui";
import { SourceFulfilment } from "../suppliers/source-fulfilment";
import { CataloguePanel } from "./catalogue-panel";
import { CatalogueProposalsPanel } from "./catalogue-proposals-panel";
import { OverviewTiles, WaitingTile } from "./overview-tiles";
import { AccountsPanel } from "./accounts-panel";
import { StockPanel } from "./stock-panel";
import { BusinessProfilePanel } from "../organization/business-profile";
import { PharmacyRegistrySetup } from "./pharmacy-registry-setup";
import { StockOverview } from "./stock-overview";
import { StockWorkspace } from "./stock-workspace";
import { LowStockPanel } from "./low-stock-panel";
import { LowStockOverview } from "./low-stock-overview";
import { StocktakeContinuations } from "./stocktake-continuations";
import { BatchSafety } from "./batch-safety";
import { OutletsSetup } from "./outlets-setup";
import { CounterSale } from "./counter-sale";
import { ServiceChargesSetup } from "./service-charges";
import { Prescriptions } from "./prescriptions";
import { VerificationPolicyDrafts } from "./verification-policy-drafts";
import { Returns } from "./returns";
import { DailyReport } from "./daily-report";
import { H1Register } from "./h1-register";
import { PrescriptionRegister } from "./prescription-register";
import { SalesWorklist } from "./sales-worklist";
import { WardIndentQueue } from "./ward-indent-queue";

type PharmacyIdentity = { subject: string; tenant_id: string };
// The outlet-scoped pages (#1258 D2). Dispensing is tenant-wide and has its own pages.
type PharmacyView =
  | "overview"
  | "counter"
  | "prescriptions"
  | "returns"
  | "sales"
  | "daily-report"
  | "h1-register"
  | "prescription-register"
  | "stocktake-recovery"
  | "ward-indents"
  | "stock-overview"
  | "stock"
  | "low-stock"
  | "supplier-orders"
  | "receiving"
  | "safety"
  | "catalogue"
  | "catalogue-proposals"
  | "accounts"
  | "setup";
const DESCRIPTIONS: Record<PharmacyView, string> = {
  overview: "What needs attention at this outlet, most urgent first.",
  counter: "Sell OTC medicines from sellable stock and print the GST invoice.",
  prescriptions: "Record prescriptions and their scanned pages, kept private and virus-scanned.",
  returns: "Take medicine back against its invoice: a GST credit note, a refund, and quarantine.",
  sales: "Every sale at this outlet, what was credited back, and what is still owed.",
  "daily-report": "Each day's sales, credit notes, payments and refunds at this outlet.",
  "h1-register":
    "Each Schedule H1 supply and its returns, as recorded at the sale, for inspection.",
  "prescription-register":
    "Every Schedule G, H and H1 supply on a prescription and its returns, for inspection.",
  "ward-indents":
    "Patient medicine requests from wards: issue them at the counter or close them short.",
  "stocktake-recovery": "Inspect retained count outcomes or cancel unfinished work at this outlet.",
  "stock-overview": "Stock, expiry and recorded purchase value across your accessible outlets.",
  stock: "What each outlet holds, by product and batch, with reconciliation and export.",
  "low-stock": "Available stock at or below its minimum, with accountable reorder settings.",
  "supplier-orders":
    "Accept supplier orders, reserve eligible stock and record attributable dispatches.",
  receiving: "Register manufacturer lots, receive them into quarantine and record movements.",
  safety: "Batches nearing expiry or under a safety concern, and their release decisions.",
  catalogue: "Product identities and their history for this pharmacy.",
  "catalogue-proposals":
    "Private source preparation and proposed medicine identities for this outlet.",
  accounts: "Supplier bills, payments, adjustments and outstanding balances.",
  setup: "Pharmacies, outlets, hospital links and who can work at each outlet.",
};
export function PharmacyWorkspace({ view }: { view: PharmacyView }) {
  const identity = useApiQuery<PharmacyIdentity>(
    ["iam", "me", "permissions"],
    "/iam/me/permissions",
  );
  if (identity.isError)
    return (
      <RequestFailure
        message="Could not verify your active tenant."
        retry={identity.refetch}
        error={identity.error}
      />
    );
  if (!identity.data) return <p role="status">Loading pharmacy workspace…</p>;
  // Suspense: an outlet page reads its starting filter from the URL (#576 D4).
  return (
    <Suspense fallback={<p role="status">Loading pharmacy workspace…</p>}>
      <TenantPharmacy key={identity.data.tenant_id} identity={identity.data} view={view} />
    </Suspense>
  );
}
const selectionSchema = z.object({
  pharmacyId: z.string().guid().or(z.literal("")),
  outletId: z.string().guid().or(z.literal("")),
});
function rememberPharmacySelection(storageKey: string, value: z.infer<typeof selectionSchema>) {
  try {
    sessionStorage.setItem(storageKey, JSON.stringify(value));
  } catch {
    /* Selection persistence is optional; every API request is authorised independently. */
  }
}

function TenantPharmacy({ identity, view }: { identity: PharmacyIdentity; view: PharmacyView }) {
  const { can } = usePermissions();
  const workspace = useWorkspaceContext();
  const storageKey = `helivanta:pharmacy:scope:${identity.tenant_id}`;
  // Read as it is now, not once at mount: a rail link back to this same
  // page drops the address's scope and must land on the latest choice.
  const readSaved = () => {
    try {
      return selectionSchema.parse(JSON.parse(sessionStorage.getItem(storageKey) ?? "null"));
    } catch {
      return { pharmacyId: "", outletId: "" };
    }
  };
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const query = params.toString();
  const leave = useConfirmLeave();
  const { pending: navigationPending, isPending: isNavigationPending } = useNavigationPending();
  // The address first, so a shared link opens the outlet it was copied from
  // (#1303 E8); then this tab's saved choice; then the first loaded.
  const inAddress = (key: string) => {
    const value = params.get(key) ?? "";
    return z.string().guid().safeParse(value).success ? value : "";
  };
  const addressed = !!(inAddress("pharmacy") || inAddress("outlet"));
  const selection = addressed
    ? { pharmacyId: inAddress("pharmacy"), outletId: inAddress("outlet") }
    : readSaved();
  function select(value: z.infer<typeof selectionSchema>) {
    // A page, its cursor and an open record belong to one outlet's list:
    // another outlet's list opens at its first page with nothing open,
    // keeping the tab and filters (#576, #1303 E8).
    leave(() => {
      const kept = new URLSearchParams(params);
      // A location, product or lot id belongs to one outlet too: another
      // outlet would be asked for an id it does not have (#1303 E8).
      for (const key of ["page", "cursor", "open", "new", "at", "location", "product"])
        kept.delete(key);
      kept.set("pharmacy", value.pharmacyId);
      if (value.outletId) kept.set("outlet", value.outletId);
      else kept.delete("outlet");
      router.replace(`${pathname}?${kept}`);
      rememberPharmacySelection(storageKey, value);
    });
  }
  // The dashboard's "See all" opens setup on only the pharmacies missing
  // organisation details (#1767); the API applies the filter for a registry manager.
  const missingDetails = view === "setup" && params.get("business_profile") === "missing";
  const pharmacies = useApiPagedQuery<PharmacyOrganization>(
    ["pharmacy", identity.tenant_id, "organizations", missingDetails],
    missingDetails ? "/pharmacy/pharmacies?business_profile=missing" : "/pharmacy/pharmacies",
  );
  const pharmacy = selection.pharmacyId
    ? pharmacies.items.find((row) => row.id === selection.pharmacyId)
    : pharmacies.items[0];
  const outlets = useApiPagedQuery<PharmacyOutlet>(
    ["pharmacy", identity.tenant_id, pharmacy?.id, "outlets"],
    `/pharmacy/pharmacies/${pharmacy?.id ?? ""}/outlets`,
    { enabled: !!pharmacy },
  );
  // An outlet asked for and not loaded stays unresolved: "Choose an outlet",
  // never another outlet in its place. Fail closed, so an open record from
  // one outlet is never looked up under another (#1303 E8).
  const outlet = selection.outletId
    ? outlets.items.find((row) => row.id === selection.outletId)
    : outlets.items[0];
  // What resolved is written into the address, so a copied address always
  // carries it, and saved as this tab's working outlet.
  const pharmacyId = pharmacy?.id ?? "";
  const outletId = outlet?.id ?? "";
  useEffect(() => {
    if (navigationPending || isNavigationPending() || !pharmacyId || !outletId) return;
    const current = new URL(window.location.href);
    if (current.pathname !== pathname || current.searchParams.toString() !== query) return;
    rememberPharmacySelection(storageKey, { pharmacyId, outletId });
    if (
      current.searchParams.get("pharmacy") === pharmacyId &&
      current.searchParams.get("outlet") === outletId
    )
      return;
    current.searchParams.set("pharmacy", pharmacyId);
    current.searchParams.set("outlet", outletId);
    window.history.replaceState(null, "", `${current.pathname}${current.search}${current.hash}`);
  }, [pharmacyId, outletId, pathname, query, storageKey, navigationPending, isNavigationPending]);
  return (
    <>
      <PageHeading
        description={DESCRIPTIONS[view]}
        actions={
          <div className="grid w-full gap-4 sm:w-xl sm:grid-cols-2">
            {pharmacies.items.length > 0 && (
              <div data-picker>
                <Field id="pharmacy-organization" label="Pharmacy">
                  <SelectControl
                    id="pharmacy-organization"
                    value={pharmacy?.id ?? ""}
                    onValueChange={(pharmacyId) => select({ pharmacyId, outletId: "" })}
                    options={pharmacies.items.map((row) => ({ value: row.id, label: row.name }))}
                  />
                </Field>
                <LoadMore
                  label="Load more pharmacies"
                  hasMore={pharmacies.hasMore}
                  isLoading={pharmacies.isFetchingMore}
                  onClick={pharmacies.loadMore}
                />
              </div>
            )}
            {/* On Outlets & access the list below is the outlet chooser (#1303 E6). */}
            {outlets.items.length > 0 && view !== "setup" && view !== "stock-overview" && (
              <div data-picker>
                <Field id="pharmacy-outlet" label="Outlet">
                  <SelectControl
                    id="pharmacy-outlet"
                    value={outlet?.id ?? ""}
                    onValueChange={(outletId) =>
                      select({ pharmacyId: pharmacy?.id ?? "", outletId })
                    }
                    options={outlets.items.map((row) => ({ value: row.id, label: row.name }))}
                  />
                </Field>
                <LoadMore
                  label="Load more outlets"
                  hasMore={outlets.hasMore}
                  isLoading={outlets.isFetchingMore}
                  onClick={outlets.loadMore}
                />
              </div>
            )}
          </div>
        }
      />
      {view === "overview" && workspace.kind === "hospital" && can("pharmacy.dispense.read") && (
        <div className="mb-4">
          <WaitingTile />
        </div>
      )}
      {pharmacies.isError ? (
        <RequestFailure
          message="Could not load your pharmacies."
          retry={pharmacies.retry}
          error={pharmacies.error}
        />
      ) : pharmacies.isPending ? (
        <p role="status">Loading pharmacies…</p>
      ) : !pharmacy ? (
        <DirectoryEmpty selected={!!selection.pharmacyId} setup={view === "setup"} />
      ) : view === "stock-overview" ? (
        can("pharmacy.stock.read") ? (
          <StockOverview
            key={`${identity.tenant_id}:${pharmacy.id}`}
            scope={{ tenantId: identity.tenant_id, pharmacyId: pharmacy.id }}
          />
        ) : (
          <p>You do not have permission to read stock.</p>
        )
      ) : view === "setup" ? (
        <>
          {can("pharmacy.access.manage") && (
            <BusinessProfilePanel
              tenantId={identity.tenant_id}
              kind="pharmacy"
              resourceId={pharmacy.id}
              // "See all" lists only pharmacies missing details; the dashboard prompt has its own page (#1938).
              defaultOpen={missingDetails}
            />
          )}
          <OutletsSetup
            tenantId={identity.tenant_id}
            pharmacy={pharmacy}
            subject={identity.subject}
            outlets={outlets}
            onRegistered={(pharmacyId) => select({ pharmacyId, outletId: "" })}
          />
        </>
      ) : outlets.isError ? (
        <RequestFailure
          message="Could not load this pharmacy's outlets."
          retry={outlets.retry}
          error={outlets.error}
        />
      ) : outlets.isPending ? (
        <p role="status">Loading outlets…</p>
      ) : outlet ? (
        <OutletPharmacy
          key={`${identity.tenant_id}:${pharmacy.id}:${outlet.id}:${outlet.timezone}`}
          outlet={outlet}
          subject={identity.subject}
          ownership={pharmacy.ownership_type}
          scope={{ tenantId: identity.tenant_id, pharmacyId: pharmacy.id, outletId: outlet.id }}
          view={view}
        />
      ) : (
        <Panel>
          <h3 className="font-semibold">
            {selection.outletId ? "Choose an outlet" : "No outlets available"}
          </h3>
          <p className="mt-2 text-sm text-muted-foreground">
            Choose an outlet from this pharmacy, load more above, or ask your administrator to
            register one.
          </p>
        </Panel>
      )}
      {/* No pharmacy yet: register the first. With one, the setup page has its own. */}
      {/* Only once the directory is known to be empty: mounted while it
          loads, the form would be replaced, and anything typed lost. */}
      {view === "setup" &&
        !pharmacies.isPending &&
        !pharmacies.isError &&
        !pharmacy &&
        can("pharmacy.access.manage") && (
          <PharmacyRegistrySetup
            tenantId={identity.tenant_id}
            onRegistered={(pharmacyId) => select({ pharmacyId, outletId: "" })}
          />
        )}
    </>
  );
}
function DirectoryEmpty({ selected, setup }: { selected: boolean; setup: boolean }) {
  const [title, hint] = selected
    ? [
        "Choose a pharmacy",
        "Your saved pharmacy is not in the loaded directory. Choose one or load more above.",
      ]
    : setup
      ? [
          "No pharmacy registered yet",
          "Register the first pharmacy below. A hospital is not required.",
        ]
      : [
          "No pharmacies available",
          "Ask your administrator to register a pharmacy and grant outlet access. A hospital is not required.",
        ];
  return (
    <Panel>
      <h3 className="font-semibold">{title}</h3>
      <p className="mt-2 text-sm text-muted-foreground">{hint}</p>
    </Panel>
  );
}
// Setup never renders an outlet's pages (#1303 E6), so this is always another
// page; a grant manager is linked straight to the outlet's own pane.
function NoOutletAccess({ canGrant, scope }: { canGrant: boolean; scope: PharmacyScope }) {
  return (
    <Panel>
      <h3 className="font-semibold">You don't have access to this outlet yet</h3>
      <p className="mt-2 text-sm text-muted-foreground">
        {canGrant
          ? "Outlet access is granted per person, administrators included."
          : "Ask your administrator to grant you access to this outlet."}
      </p>
      {canGrant && (
        <Link
          href={`/pharmacy/setup?${new URLSearchParams({ pharmacy: scope.pharmacyId, outlet: scope.outletId, open: scope.outletId })}`}
          className="mt-3 inline-flex text-sm font-medium text-(--hms-accent) hover:underline"
        >
          Grant access in Setup
        </Link>
      )}
    </Panel>
  );
}
function OutletPharmacy({
  outlet,
  subject,
  ownership,
  scope,
  view,
}: {
  outlet: PharmacyOutlet;
  subject: string;
  ownership: PharmacyOrganization["ownership_type"];
  scope: PharmacyScope;
  view: PharmacyView;
}) {
  const { can } = usePermissions();
  const release = useReleaseCapabilities();
  const returnSale = useSearchParams().get("sale") ?? undefined;
  const access = useApiQuery<{ level: "reader" | "editor" }>(
    pharmacyKey(scope, "access"),
    `${pharmacyRoot(scope)}/access`,
    { gcTime: 0, refetchOnWindowFocus: true, enabled: view !== "supplier-orders" },
  );
  return (
    <>
      <p className="mb-4 text-xs text-muted-foreground">Times are in {outlet.timezone}.</p>
      {view === "supplier-orders" ? (
        ownership === "hospital_owned" ? (
          <p>Use the hospital department workspace for a hospital-owned pharmacy source.</p>
        ) : (
          <SourceFulfilment
            scope={{
              tenantId: scope.tenantId,
              subject,
              product: "pharmacy",
              organizationId: scope.pharmacyId,
              locationId: scope.outletId,
            }}
          />
        )
      ) : access.isPending ? (
        <p role="status">Checking pharmacy access…</p>
      ) : access.error instanceof ApiError && access.error.status === 404 ? (
        // 404 is the server's settled "no grant here"; retrying cannot change it (#1285).
        <NoOutletAccess canGrant={can("pharmacy.access.manage")} scope={scope} />
      ) : access.isError ? (
        <RequestFailure
          message="Could not check your access to this outlet. Try again in a moment."
          retry={access.refetch}
          error={access.error}
        />
      ) : view === "stocktake-recovery" ? (
        can("pharmacy.stock.read") ? (
          <StocktakeContinuations
            key={subject}
            scope={{ ...scope, subject }}
            timeZone={outlet.timezone}
            showEmpty
            canCancel={access.data?.level === "editor" && can("pharmacy.stock.correct")}
          />
        ) : (
          <p>You do not have permission to read stock.</p>
        )
      ) : view === "ward-indents" ? (
        can("pharmacy.indent.fulfil") ? (
          <WardIndentQueue
            key={subject}
            scope={scope}
            timeZone={outlet.timezone}
            canFulfil={
              access.data?.level === "editor" &&
              can("pharmacy.indent.fulfil") &&
              can("pharmacy.sale.create")
            }
            canReturn={
              access.data?.level === "editor" &&
              can("pharmacy.sale.return") &&
              release.available(capabilityForPage("/pharmacy/returns"))
            }
          />
        ) : (
          <p>You do not have permission to fulfil ward indents.</p>
        )
      ) : view === "setup" ? null : view === "low-stock" ? (
        can("pharmacy.stock.read") ? (
          <div className="space-y-5">
            <LowStockOverview scope={scope} />
            <LowStockPanel
              key={subject}
              subject={subject}
              scope={scope}
              canConfigure={access.data?.level === "editor" && can("pharmacy.catalogue.write")}
              canReviewConsumption={
                !release.isTransitioning &&
                !release.isLoading &&
                !release.error &&
                release.available(capabilityForPanel("pharmacy.low_stock.consumption"))
              }
            />
          </div>
        ) : (
          <p>You do not have permission to read stock.</p>
        )
      ) : view === "overview" ? (
        <OverviewTiles scope={scope} outlet={outlet} />
      ) : view === "counter" ? (
        <div className="space-y-6">
          <CounterSale
            canLinkBarcode={access.data?.level === "editor" && can("pharmacy.catalogue.write")}
            scope={scope}
            timeZone={outlet.timezone}
            canSell={access.data?.level === "editor" && can("pharmacy.sale.create")}
            canManageProfile={access.data?.level === "editor" && can("pharmacy.tax.manage")}
            canDiscount={can("pharmacy.sale.discount")}
            canRefund={access.data?.level === "editor" && can("pharmacy.sale.return")}
            canManageDiscount={access.data?.level === "editor" && can("pharmacy.discount.manage")}
          />
          {access.data?.level === "editor" &&
            (can("pharmacy.service_charge.declare") || can("pharmacy.service_charge.review")) && (
              <ServiceChargesSetup
                scope={scope}
                currency={countryProfile(outlet.country_code)?.currency ?? ""}
                today={new Intl.DateTimeFormat("en-CA", { timeZone: outlet.timezone }).format(
                  new Date(),
                )}
                canDeclare={can("pharmacy.service_charge.declare")}
                canReview={can("pharmacy.service_charge.review")}
              />
            )}
        </div>
      ) : view === "h1-register" ? (
        <H1Register
          scope={scope}
          // The outlet's own date (en-CA formats as YYYY-MM-DD).
          today={new Intl.DateTimeFormat("en-CA", { timeZone: outlet.timezone }).format(new Date())}
        />
      ) : view === "prescription-register" ? (
        <PrescriptionRegister
          scope={scope}
          today={new Intl.DateTimeFormat("en-CA", { timeZone: outlet.timezone }).format(new Date())}
        />
      ) : view === "sales" ? (
        <SalesWorklist
          scope={scope}
          today={new Intl.DateTimeFormat("en-CA", { timeZone: outlet.timezone }).format(new Date())}
        />
      ) : view === "daily-report" ? (
        <DailyReport
          scope={scope}
          today={new Intl.DateTimeFormat("en-CA", { timeZone: outlet.timezone }).format(new Date())}
        />
      ) : view === "returns" ? (
        <Returns
          scope={scope}
          initialSaleId={returnSale}
          canReturn={access.data?.level === "editor" && can("pharmacy.sale.return")}
        />
      ) : view === "prescriptions" ? (
        <div className="space-y-6">
          <Prescriptions
            scope={scope}
            canRecord={access.data?.level === "editor" && can("pharmacy.prescription.record")}
            reviewSubject={
              can("pharmacy.prescription.read") && release.available("unreleased")
                ? subject
                : undefined
            }
          />

          {access.data?.level === "editor" &&
            can("pharmacy.access.manage") &&
            release.available("unreleased") && (
              <VerificationPolicyDrafts scope={{ ...scope, subject }} timeZone={outlet.timezone} />
            )}
        </div>
      ) : view === "accounts" ? (
        <AccountsPanel
          scope={scope}
          subject={subject}
          timeZone={outlet.timezone}
          defaultCurrency={countryProfile(outlet.country_code)?.currency ?? ""}
          writable={access.data?.level === "editor"}
        />
      ) : view === "catalogue-proposals" ? (
        <CatalogueProposalsPanel
          scope={{ ...scope, subject }}
          timeZone={outlet.timezone}
          writable={
            access.data?.level === "editor" &&
            can("pharmacy.catalogue.read") &&
            can("pharmacy.catalogue.write")
          }
        />
      ) : view === "catalogue" ? (
        <CataloguePanel
          key={subject}
          scope={{ ...scope, subject }}
          timeZone={outlet.timezone}
          defaultCurrency={countryProfile(outlet.country_code)?.currency ?? ""}
          writable={
            access.data?.level === "editor" &&
            can("pharmacy.catalogue.read") &&
            can("pharmacy.catalogue.write")
          }
          countryCode={outlet.country_code}
          canManageTax={access.data?.level === "editor" && can("pharmacy.tax.manage")}
          canDeclarePrice={access.data?.level === "editor" && can("pharmacy.price_control.declare")}
          canReviewPrice={access.data?.level === "editor" && can("pharmacy.price_control.review")}
          canDeclareCategory={access.data?.level === "editor" && can("pharmacy.category.declare")}
          canReviewCategory={access.data?.level === "editor" && can("pharmacy.category.review")}
          canDeclareSchedule={access.data?.level === "editor" && can("pharmacy.schedule.declare")}
          canReviewSchedule={access.data?.level === "editor" && can("pharmacy.schedule.review")}
          canCountersignSchedule={
            access.data?.level === "editor" && can("pharmacy.schedule.countersign")
          }
        />
      ) : view === "stock" ? (
        <StockWorkspace
          scope={scope}
          subject={subject}
          timeZone={outlet.timezone}
          canCount={access.data?.level === "editor" && can("pharmacy.stock.correct")}
          canConfigure={
            access.data?.level === "editor" &&
            can("pharmacy.catalogue.read") &&
            can("pharmacy.catalogue.write")
          }
        />
      ) : view === "safety" ? (
        <BatchSafety scope={scope} timeZone={outlet.timezone} />
      ) : (
        <StockPanel
          canLinkBarcode={access.data?.level === "editor" && can("pharmacy.catalogue.write")}
          scope={scope}
          timeZone={outlet.timezone}
          writable={access.data?.level === "editor" && can("pharmacy.stock.receive")}
          correctable={access.data?.level === "editor" && can("pharmacy.stock.correct")}
          releasable={access.data?.level === "editor" && can("pharmacy.stock.release")}
        />
      )}
    </>
  );
}
