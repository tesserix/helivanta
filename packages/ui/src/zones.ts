import {
  Ambulance,
  ArrowLeftRight,
  BadgeCheck,
  Banknote,
  BedDouble,
  BellRing,
  BookOpen,
  Boxes,
  Warehouse,
  Building,
  Building2,
  CalendarCog,
  CalendarDays,
  CalendarOff,
  CalendarX,
  Clock,
  ClipboardCheck,
  ClipboardList,
  Contact,
  BriefcaseMedical,
  Factory,
  FileText,
  FilePenLine,
  FileScan,
  Fingerprint,
  FlaskConical,
  HeartHandshake,
  HeartPulse,
  Hospital,
  Hourglass,
  IdCard,
  Layers,
  LayoutDashboard,
  Gauge,
  ListChecks,
  Network,
  ShoppingCart,
  PackagePlus,
  PackageMinus,
  Truck,
  Palette,
  CreditCard,
  Pill,
  Receipt,
  ReceiptText,
  Scale,
  Settings,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Stethoscope,
  Store,
  Tablets,
  Undo2,
  ScrollText,
  Timer,
  Users,
  Wallet,
  type LucideIcon,
  BookText,
} from "lucide-react";
import { capabilityForPage, type ReleaseCapabilityKey, type WorkspaceKind } from "@helivanta/api";

export type ZonePage = {
  workspaceKinds?: WorkspaceKind[];
  label: string;
  href: string;
  icon: LucideIcon;
  permission: string;
  alternativePermissions?: string[];
  /** Heading the page panel shows before the first page of a run (#1258 D1). */
  section?: string;
};

export type ZoneHue = "rose" | "amber" | "violet";

// The rail groups zones by use (#1270 D1); `admin` sits at the foot of the rail.
export type ZoneGroup = "overview" | "care" | "operations" | "admin";

export type Zone = {
  workspaceKinds: WorkspaceKind[] | "shared";
  key: string;
  label: string;
  /** Shown under the icon on a collapsed rail; at most 9 characters (#1286 D2). */
  railLabel: string;
  icon: LucideIcon;
  href: string;
  permission: string;
  hue: ZoneHue;
  group: ZoneGroup;
  /** "full" drops the content cap on every page of the zone, so moving between
   * its pages never changes the width (#1366). Pages cannot set their own. */
  width?: "full";
  pages: ZonePage[];
};

// Single source of zone navigation. Adding a zone is one entry here.
// All hrefs are absolute paths within the one app (apps/shell); HmsShell
// renders them with next/link, so moving between zones is client-side
// navigation (#933).
export const ZONES: Zone[] = [
  {
    key: "dashboard",
    workspaceKinds: "shared",
    width: "full",
    label: "Dashboard",
    railLabel: "Dashboard",
    icon: LayoutDashboard,
    href: "/dashboard",
    permission: "public",
    hue: "rose",
    group: "overview",
    pages: [{ label: "Overview", href: "/dashboard", icon: LayoutDashboard, permission: "public" }],
  },
  {
    key: "patients",
    workspaceKinds: ["hospital"],
    label: "Patients",
    railLabel: "Patients",
    icon: Users,
    href: "/patients",
    permission: "patient.read",
    hue: "rose",
    group: "care",
    pages: [
      { label: "Patient registry", href: "/patients", icon: Users, permission: "patient.read" },
    ],
  },
  {
    key: "medicore",
    workspaceKinds: ["hospital"],
    label: "MediCore",
    railLabel: "MediCore",
    icon: HeartPulse,
    href: "/medicore/opd",
    permission: "medicore.visit.read",
    hue: "rose",
    group: "care",
    pages: [
      { label: "OPD", href: "/medicore/opd", icon: Stethoscope, permission: "medicore.visit.read" },
      { label: "IPD", href: "/medicore/ipd", icon: BedDouble, permission: "medicore.visit.read" },
    ],
  },
  {
    key: "lab",
    workspaceKinds: ["hospital"],
    label: "Lab",
    railLabel: "Lab",
    icon: FlaskConical,
    href: "/lab",
    permission: "lab.order.read",
    hue: "violet",
    group: "care",
    pages: [{ label: "Orders", href: "/lab", icon: FlaskConical, permission: "lab.order.read" }],
  },
  {
    key: "pharmacy",
    workspaceKinds: ["hospital", "pharmacy"],
    label: "PharmaConnect",
    railLabel: "Pharmacy",
    icon: Pill,
    href: "/pharmacy",
    permission: "public",
    hue: "amber",
    group: "care",
    width: "full",
    pages: [
      // What needs attention, for every outlet role (#576). A doctor, who
      // only reads the queue, lands on the queue instead.
      {
        label: "Overview",
        href: "/pharmacy",
        icon: Gauge,
        permission: "pharmacy.catalogue.read",
      },
      {
        section: "Dispensing",
        label: "Counter sale",
        href: "/pharmacy/counter",
        icon: ShoppingCart,
        permission: "pharmacy.sale.read",
      },
      {
        section: "Dispensing",
        label: "Returns",
        href: "/pharmacy/returns",
        icon: Undo2,
        permission: "pharmacy.sale.read",
      },
      {
        section: "Dispensing",
        label: "Sales",
        href: "/pharmacy/sales",
        icon: Receipt,
        permission: "pharmacy.sale.read",
      },
      {
        section: "Dispensing",
        label: "Daily sales",
        href: "/pharmacy/daily-report",
        icon: CalendarDays,
        permission: "pharmacy.sale.read",
      },
      {
        section: "Dispensing",
        label: "H1 register",
        href: "/pharmacy/h1-register",
        icon: ScrollText,
        permission: "pharmacy.prescription.read",
      },
      {
        section: "Dispensing",
        label: "Prescription register",
        href: "/pharmacy/prescription-register",
        icon: BookText,
        permission: "pharmacy.prescription.read",
      },
      {
        section: "Dispensing",
        label: "Prescriptions",
        href: "/pharmacy/prescriptions",
        icon: FileScan,
        permission: "pharmacy.prescription.read",
      },
      {
        section: "Dispensing",
        label: "Past dispenses",
        href: "/pharmacy/dispense",
        icon: ListChecks,
        permission: "pharmacy.dispense.read",
      },
      {
        section: "Dispensing",
        label: "Medication list",
        href: "/pharmacy/medications",
        icon: Tablets,
        permission: "pharmacy.medication.read",
      },
      {
        section: "Dispensing",
        label: "Ward indents",
        href: "/pharmacy/ward-indents",
        workspaceKinds: ["hospital"],
        icon: ClipboardCheck,
        permission: "pharmacy.indent.fulfil",
      },
      {
        section: "Dispensing",
        label: "Ward medicine requests",
        href: "/pharmacy/ward-indent-requests",
        workspaceKinds: ["hospital"],
        icon: FileText,
        permission: "pharmacy.indent.read",
      },
      {
        section: "Inventory",
        label: "Low stock",
        href: "/pharmacy/low-stock",
        icon: PackageMinus,
        permission: "pharmacy.stock.read",
      },
      {
        section: "Inventory",
        label: "Stock across outlets",
        href: "/pharmacy/stock-overview",
        icon: Warehouse,
        permission: "pharmacy.stock.read",
      },
      {
        section: "Inventory",
        label: "Stock on hand",
        href: "/pharmacy/stock",
        icon: Boxes,
        permission: "pharmacy.stock.read",
      },
      {
        section: "Inventory",
        label: "Supplier fulfilment",
        href: "/pharmacy/supplier-orders",
        icon: Truck,
        permission: "supply.supplier_order.read",
      },
      {
        section: "Inventory",
        label: "Receiving",
        href: "/pharmacy/receiving",
        icon: PackagePlus,
        permission: "pharmacy.stock.read",
      },
      {
        section: "Inventory",
        label: "Expiry & safety",
        href: "/pharmacy/safety",
        icon: ShieldAlert,
        permission: "pharmacy.stock.read",
      },
      {
        section: "Inventory",
        label: "Product catalogue",
        href: "/pharmacy/catalogue",
        icon: BookOpen,
        permission: "pharmacy.catalogue.read",
      },
      {
        section: "Inventory",
        label: "Catalogue proposals",
        href: "/pharmacy/catalogue-proposals",
        icon: FilePenLine,
        permission: "pharmacy.catalogue.read",
      },
      {
        section: "Recovery",
        label: "Retained stocktakes",
        href: "/pharmacy/stocktake-recovery",
        icon: ClipboardList,
        permission: "pharmacy.stock.read",
      },
      {
        section: "Purchasing",
        label: "Supplier bills",
        href: "/pharmacy/accounts",
        icon: ReceiptText,
        permission: "pharmacy.accounts.read",
      },
      {
        section: "Staff",
        label: "Staff source",
        href: "/pharmacy/staff",
        icon: Contact,
        permission: "pharmacy.catalogue.read",
      },
      {
        section: "Setup",
        label: "Outlets & access",
        href: "/pharmacy/setup",
        icon: Store,
        permission: "pharmacy.access.manage",
      },
    ],
  },
  {
    key: "emergency",
    workspaceKinds: ["hospital"],
    label: "EmergencyConnect",
    railLabel: "Emergency",
    icon: Ambulance,
    href: "/emergency",
    permission: "public",
    hue: "rose",
    group: "care",
    pages: [
      {
        label: "Operating bases & reports",
        href: "/emergency",
        icon: Building,
        permission: "emergency.base.read",
      },
      {
        label: "My crew assignments",
        href: "/emergency/crew",
        icon: Ambulance,
        permission: "emergency.crew.read",
      },
      {
        label: "Hospital receiving",
        href: "/emergency/receiving",
        icon: Hospital,
        permission: "emergency.receiving.read",
      },
    ],
  },
  {
    // The billing desk (#197–#199): its own zone, since the billing desk
    // (receptionists) holds no MediCore clinical read.
    key: "billing",
    workspaceKinds: ["hospital"],
    label: "Billing",
    railLabel: "Billing",
    icon: Banknote,
    href: "/billing",
    permission: "billing.account.read",
    hue: "amber",
    group: "operations",
    pages: [
      {
        label: "Billing desk",
        href: "/billing",
        icon: Banknote,
        permission: "billing.account.read",
      },
    ],
  },
  {
    key: "supply",
    workspaceKinds: ["hospital"],
    label: "Supply Connect",
    railLabel: "Supply",
    icon: Building2,
    href: "/supply/parties",
    permission: "supply.directory.read",
    hue: "amber",
    group: "operations",
    pages: [
      {
        label: "Organisations & suppliers",
        href: "/supply/parties",
        icon: Building2,
        permission: "supply.directory.read",
      },
      {
        label: "Supplier Staff",
        href: "/supply/staff",
        icon: Contact,
        permission: "supply.directory.read",
      },
    ],
  },
  {
    key: "workforce",
    workspaceKinds: ["hospital"],
    width: "full",
    label: "Staff",
    railLabel: "Staff",
    icon: IdCard,
    href: "/workforce",
    permission: "public",
    hue: "rose",
    group: "operations",
    pages: [
      { label: "Staff directory", href: "/workforce", icon: Contact, permission: "public" },
      {
        label: "Pharmacy Staff",
        href: "/workforce/pharmacy-staff",
        workspaceKinds: ["hospital", "pharmacy"],
        icon: BriefcaseMedical,
        permission: "public",
      },
      {
        label: "Supplier Staff",
        href: "/workforce/supplier-staff",
        icon: Factory,
        permission: "public",
      },
      {
        label: "Shared supplier shipments",
        href: "/workforce/shared-shipments",
        icon: Truck,
        permission: "partner.shipment.read",
      },
      {
        label: "Partner teams",
        href: "/workforce/partner-teams",
        icon: Network,
        permission: "public",
      },
      {
        label: "Department teams",
        href: "/workforce/department-teams",
        icon: Users,
        permission: "public",
      },
      {
        label: "Posting preparation",
        href: "/workforce/postings",
        icon: Building,
        permission: "public",
      },
      {
        label: "Posting reviews",
        href: "/workforce/posting-reviews",
        icon: ListChecks,
        permission: "public",
      },
      {
        label: "Pharmacy relationships",
        href: "/workforce/pharmacy-relationships",
        icon: Pill,
        permission: "public",
      },
      {
        label: "Posting cutoffs",
        href: "/workforce/posting-cutoffs",
        icon: CalendarOff,
        permission: "public",
      },
      {
        label: "Employment reviews",
        href: "/workforce/employment-reviews",
        icon: ScrollText,
        permission: "public",
      },
      {
        label: "Person reviews",
        href: "/workforce/person-reviews",
        icon: FileScan,
        permission: "public",
      },
      {
        label: "Staff access",
        href: "/workforce/access",
        workspaceKinds: ["hospital", "pharmacy"],
        icon: ShieldCheck,
        permission: "iam.assignment.manage",
        alternativePermissions: ["iam.member.manage", "iam.assignment.review"],
      },
      {
        label: "HR setup",
        href: "/workforce/setup",
        icon: SlidersHorizontal,
        permission: "public",
      },
      { label: "Shifts", href: "/workforce/shifts", icon: Clock, permission: "public" },
      {
        label: "Roster setup",
        href: "/workforce/roster-setup",
        icon: Layers,
        permission: "public",
      },
      {
        label: "Roster policy",
        href: "/workforce/roster-policy",
        icon: Scale,
        permission: "public",
      },
      { label: "Rosters", href: "/workforce/rosters", icon: CalendarDays, permission: "public" },
      {
        label: "Leave setup",
        href: "/workforce/leave-setup",
        icon: CalendarCog,
        permission: "public",
      },
      {
        label: "Leave balances",
        href: "/workforce/leave-balances",
        icon: Hourglass,
        permission: "public",
      },
      {
        label: "Leave requests",
        href: "/workforce/leave-requests",
        icon: CalendarX,
        permission: "public",
      },
      {
        label: "Review leave",
        href: "/workforce/leave-review",
        icon: ClipboardCheck,
        permission: "public",
      },
      {
        label: "Leave reports",
        href: "/workforce/leave-reports",
        icon: FileText,
        permission: "public",
      },
      {
        label: "Duty exchanges",
        href: "/workforce/duty-exchanges",
        icon: ArrowLeftRight,
        permission: "public",
      },
      {
        label: "Overtime",
        href: "/workforce/overtime",
        icon: Timer,
        permission: "public",
      },
      {
        label: "Attendance",
        href: "/workforce/attendance",
        icon: Fingerprint,
        permission: "public",
      },
      {
        label: "Credential register",
        href: "/workforce/credentials",
        icon: BadgeCheck,
        permission: "workforce.enrollment.manage",
      },
      {
        label: "Credential reminders",
        href: "/workforce/credential-reminders",
        icon: BellRing,
        permission: "workforce.enrollment.manage",
      },
      {
        label: "Payroll setup",
        href: "/workforce/payroll-setup",
        icon: Wallet,
        permission: "workforce.payroll.view",
      },
      {
        label: "Benefits",
        href: "/workforce/benefits",
        icon: HeartHandshake,
        permission: "workforce.benefits.view",
      },
    ],
  },
  {
    key: "docs",
    workspaceKinds: "shared",
    label: "Documentation",
    railLabel: "Docs",
    icon: BookOpen,
    href: "/docs",
    permission: "public",
    hue: "violet",
    group: "admin",
    width: "full",
    pages: [{ label: "Documentation", href: "/docs", icon: BookOpen, permission: "public" }],
  },
  {
    key: "settings",
    workspaceKinds: "shared",
    label: "Settings",
    railLabel: "Settings",
    icon: Settings,
    href: "/settings/branding",
    permission: "public",
    hue: "violet",
    group: "admin",
    pages: [
      {
        label: "Workspace security",
        href: "/settings/security",
        icon: Settings,
        permission: "iam.member.manage",
      },
      {
        label: "Organization structure",
        href: "/settings/organization",
        workspaceKinds: ["hospital"],
        icon: Building2,
        permission: "organization.structure.read",
      },
      {
        label: "Country policies",
        href: "/settings/country-policies",
        icon: Scale,
        permission: "workspace.country_policy.read",
      },
      {
        label: "Branding",
        href: "/settings/branding",
        icon: Palette,
        permission: "workspace.branding.manage",
      },
      {
        label: "Payments",
        href: "/settings/payments",
        icon: CreditCard,
        permission: "payments.account.manage",
      },
    ],
  },
];

// Navigation is a convenience layer: the API enforces permissions, this
// only avoids showing doors that will not open. `can("public")` resolves
// to true (packages/api/src/permissions.tsx mirrors the Go backend's
// authz.Public sentinel), so the dashboard's "public" permission keeps it
// visible without a dashboard-specific special case here. A zone whose
// pages are all filtered out is dropped too, rather than showing as an
// empty entry in the nav.
export function visibleZones(
  can: (permission: string) => boolean,
  released: (key: ReleaseCapabilityKey | "baseline" | undefined) => boolean,
  zones: Zone[] = ZONES,
  workspaceKind: WorkspaceKind | null = null,
): Zone[] {
  return zones
    .map((zone) => {
      const pages = zone.pages.filter((page) => {
        const capability = capabilityForPage(page.href);
        const kinds = page.workspaceKinds ?? zone.workspaceKinds;
        return (
          (kinds === "shared" || (workspaceKind !== null && kinds.includes(workspaceKind))) &&
          capability !== undefined &&
          released(capability) &&
          (can(page.permission) || page.alternativePermissions?.some(can))
        );
      });
      return {
        ...zone,
        pages,
        href: pages.some((page) => page.href === zone.href)
          ? zone.href
          : zone.key === "pharmacy" && pages.some((page) => page.href === "/pharmacy/setup")
            ? "/pharmacy/setup"
            : (pages[0]?.href ?? zone.href),
      };
    })
    .filter((zone) => can(zone.permission) && zone.pages.length > 0);
}

export function activeZone(path: string): Zone {
  const match = ZONES.find(
    (z) =>
      z.key !== "dashboard" &&
      (path === "/" + z.key || path.startsWith("/" + z.key + "/") || path.startsWith("/" + z.key)),
  );
  return match ?? ZONES.find((zone) => zone.key === "dashboard")!;
}

// The longest page href that `path` equals or sits under. No match marks no
// page current: aria-current on the wrong link misleads a screen reader.
// A rail link's accessible name (#1369, WCAG 2.5.3): it must hold the words
// shown, the rail label collapsed and the full label expanded.
export function railName(zone: Zone): string {
  return zone.label.toLowerCase().includes(zone.railLabel.toLowerCase())
    ? zone.label
    : `${zone.railLabel} (${zone.label})`;
}

export function activePage(zone: Zone, path: string): ZonePage | undefined {
  return zone.pages
    .filter((page) => path === page.href || path.startsWith(page.href + "/"))
    .reduce<ZonePage | undefined>(
      (best, page) => (best && best.href.length >= page.href.length ? best : page),
      undefined,
    );
}
