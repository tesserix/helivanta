package archtest

import (
	"context"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/modules/billing"
	"github.com/tesserix/helivanta/internal/modules/drugmaster"
	"github.com/tesserix/helivanta/internal/modules/emergency"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/lab"
	"github.com/tesserix/helivanta/internal/modules/mediconnect"
	"github.com/tesserix/helivanta/internal/modules/medicore"
	"github.com/tesserix/helivanta/internal/modules/organization"
	"github.com/tesserix/helivanta/internal/modules/patientmaster"
	"github.com/tesserix/helivanta/internal/modules/payments"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/internal/modules/practitioner"
	"github.com/tesserix/helivanta/internal/modules/privacy"
	"github.com/tesserix/helivanta/internal/modules/supply"
	"github.com/tesserix/helivanta/internal/modules/workforce"
	"github.com/tesserix/helivanta/internal/modules/workspace"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
)

const (
	tenantA = "11111111-1111-1111-1111-111111111111"
	tenantB = "22222222-2222-2222-2222-222222222222"
)

func allRoles() []authz.Role { return authz.SystemRoles() }

// expectedPermissions is the ground truth derived from module
// declarations: which permissions a role should hold after reconcile.
// Takes the already-computed grants rather than the registry so callers
// that iterate over multiple roles only pay GrantsFor's duplicate check
// once.
func expectedPermissions(grants []authz.Grant, role authz.Role) authz.PermissionSet {
	set := authz.PermissionSet{}
	for _, g := range grants {
		for _, r := range g.Roles {
			if r == role {
				set[g.Permission] = struct{}{}
			}
		}
	}
	return set
}

func registry(t *testing.T) *platform.Registry {
	t.Helper()
	reg := platform.NewRegistry()
	for _, m := range allModules() {
		require.NoError(t, reg.Register(m))
	}
	return reg
}

// TestPermissionMatrix is the phase gate: every role × every declared
// permission, asserted allow/deny against a real OpenFGA, in both
// tenants. The matrix is generated from the registry, so adding a module
// extends the suite automatically — a route cannot ship untested.
func TestPermissionMatrix(t *testing.T) {
	ctx := context.Background()
	reg := registry(t)
	client, err := authz.NewClient(ctx, testinfra.StartOpenFGA(t), testinfra.IsolationKey(t))
	require.NoError(t, err)

	require.NoError(t, platform.ReconcileTenant(ctx, reg, client, tenantA))
	require.NoError(t, platform.ReconcileTenant(ctx, reg, client, tenantB))

	// One user per role, a member of tenant A only.
	for _, role := range allRoles() {
		require.NoError(t, client.GrantRole(ctx, tenantA, "user-"+string(role), role))
	}

	grants, err := platform.GrantsFor(reg)
	require.NoError(t, err)
	allPerms := map[authz.Permission]struct{}{}
	for _, g := range grants {
		allPerms[g.Permission] = struct{}{}
	}

	for _, role := range allRoles() {
		role := role
		t.Run(string(role), func(t *testing.T) {
			got, err := client.Resolve(ctx, "user-"+string(role), tenantA)
			require.NoError(t, err)
			want := expectedPermissions(grants, role)

			for perm := range allPerms {
				if want.Has(perm) {
					require.Truef(t, got.Has(perm), "%s must hold %s", role, perm)
				} else {
					require.Falsef(t, got.Has(perm), "%s must NOT hold %s", role, perm)
				}
			}
		})
	}
}

// TestCrossTenantDenial is the adversarial half: a fully-privileged
// tenant_admin in tenant A must hold nothing at all in tenant B.
func TestCrossTenantDenial(t *testing.T) {
	ctx := context.Background()
	reg := registry(t)
	client, err := authz.NewClient(ctx, testinfra.StartOpenFGA(t), testinfra.IsolationKey(t))
	require.NoError(t, err)

	require.NoError(t, platform.ReconcileTenant(ctx, reg, client, tenantA))
	require.NoError(t, platform.ReconcileTenant(ctx, reg, client, tenantB))
	require.NoError(t, client.GrantRole(ctx, tenantA, "admin-a", authz.RoleTenantAdmin))

	inA, err := client.Resolve(ctx, "admin-a", tenantA)
	require.NoError(t, err)
	require.NotEmpty(t, inA.Sorted(), "sanity: the admin must hold permissions in its own tenant")

	inB, err := client.Resolve(ctx, "admin-a", tenantB)
	require.NoError(t, err)
	require.Empty(t, inB.Sorted(), "tenant A admin must hold nothing in tenant B")
}

// TestEveryGuardedRouteIsCoveredByTheMatrix fails if a module guards a
// route (per platform.Router.Declared()) with a permission that no system
// role but tenant_admin holds — such a route would be unreachable for
// everyone else, which is nearly always a declaration bug. It is the
// route half of the pair that starts with TestEveryDeclaredPermissionIsGranted
// in arch_test.go (every permission a route uses must be declared in
// Permissions()) — this test adds the other direction, that every
// permission a route uses is actually reachable by some non-admin role.
func TestEveryGuardedRouteIsCoveredByTheMatrix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reg := registry(t)
	grants, err := platform.GrantsFor(reg)
	require.NoError(t, err)
	holders := map[authz.Permission]int{}
	for _, g := range grants {
		holders[g.Permission] = len(g.Roles)
	}

	for _, m := range allModules() {
		e := gin.New()
		r := platform.NewRouter(e.Group("/v1"), dryRouteRegistrationChecker{}).WithCursorSealer(testutil.CursorSealer(t))
		m.Routes(r, platform.Deps{})
		for _, dr := range r.Declared() {
			perm := dr.Permission
			if professionalRegistryAdministration(perm) || perm == authz.Public || perm == authz.NoTenantMembership {
				continue
			}
			// Every grant gets tenant_admin appended, so a permission held
			// by exactly one role is admin-only. iam.member.manage and
			// iam.credential.revoke are the two deliberate exceptions:
			// managing membership and revoking a subject's credentials
			// platform-wide are administrative acts by design, not an
			// oversight (#781 — PermCredentialRevoke is declared with no
			// system roles precisely so only tenant_admin's implicit
			// grant reaches it).
			// Workforce hospital setup, access and HR configuration (rosters, leave, duty exchanges, overtime, attendance, payroll, identifier reveal, benefits) are also admin-only;
			// staff data still requires an independent hospital grant (ADR 0009).
			// MediCore hospital access (#80 E3) and pharmacy grant administration are likewise admin-only; pharmacists cannot self-grant outlet or financial access. Operational finance permissions are separately admin-only (ADR 0025).
			// Pharmacy relationship roles are exact scoped IAM templates, never coarse outlet operating roles.
			// Governance creation is owner-only; ledger reads/reviews also require a current exact auditor source.
			// Organization structure is tenant-governance metadata; it grants no Staff or clinical authority (ADR-0051).
			if n := holders[perm]; n <= 1 && perm != pharmacy.PermStaffBindingRead && perm != pharmacy.PermStaffBindingPrepare && perm != pharmacy.PermStaffBindingReview && perm != organization.PermPostingChoicesRead && perm != organization.PermStructureRead && perm != organization.PermStructureManage && perm != iam.PermGovernanceManage && perm != iam.PermMemberManage && perm != iam.PermCredentialRevoke && perm != emergency.PermReceivingManage && perm != emergency.PermClinicalManage && perm != emergency.PermBaseManage && perm != workforce.PermSupplierManage && perm != workforce.PermIndependentLoginManage && perm != workforce.PermIndependentLoginReview && perm != workforce.PermHospitalManage && perm != workforce.PermPostingRead && perm != workforce.PermPostingPrepare && perm != workforce.PermPostingCutoff && perm != workforce.PermPostingProposalRead && perm != workforce.PermPostingSubmit && perm != workforce.PermPostingReview && perm != workforce.PermEnrollmentManage && perm != workforce.PermDocumentManage && perm != workforce.PermCredentialReview && perm != workforce.PermBenefitsView && perm != workforce.PermBenefitsManage && perm != workforce.PermBenefitsApprove && perm != workforce.PermBenefitsExport && perm != workforce.PermMasterManage && perm != workforce.PermRosterManage && perm != workforce.PermRosterCorrect && perm != workforce.PermLeaveConfigure && perm != workforce.PermLeaveAllocate && perm != workforce.PermLeaveCorrect && perm != workforce.PermLeaveRequest && perm != workforce.PermLeaveApprove && perm != workforce.PermDutyRequest && perm != workforce.PermDutyApprove && perm != workforce.PermOvertimeConfigure && perm != workforce.PermOvertimeRequest && perm != workforce.PermOvertimeApprove && perm != workforce.PermAttendanceConfigure && perm != workforce.PermAttendanceRecord && perm != workforce.PermAttendanceCorrect && perm != workforce.PermAttendanceApprove && perm != workforce.PermAttendanceFinalise && perm != workforce.PermPayrollConfigure && perm != workforce.PermPayrollView && perm != workforce.PermPayrollApprove && perm != workforce.PermPayrollIdentifiersReveal && perm != workspace.PermBrandingManage && perm != workspace.PermCountryPolicyManage && perm != privacy.PermOfficerManage && perm != privacy.PermDeadlineManage && perm != mediconnect.PermNoticeManage && perm != patientmaster.PermPatientAccessManage && perm != patientmaster.PermRegistrationReplay && perm != medicore.PermAccessManage && perm != medicore.PermBedConfigure && perm != billing.PermAccessManage && perm != billing.PermRateManage && perm != billing.PermCounterManage && perm != billing.PermShiftAuthorise && perm != billing.PermCollectionRead && perm != billing.PermTaxManage && perm != billing.PermDiscountManage && perm != billing.PermDiscountApprove && perm != patientmaster.PermConsentAuthorityReview && perm != patientmaster.PermProxyAuthorityReview && perm != patientmaster.PermSharingNoticeReview && perm != patientmaster.PermSharingRecipientReview && perm != patientmaster.PermPharmacyAffiliationReview && perm != pharmacy.PermAccessManage && perm != payments.PermAccountManage && perm != pharmacy.PermTaxManage && perm != pharmacy.PermStockCorrect && perm != pharmacy.PermAccountsRead && perm != pharmacy.PermAccountsWrite && perm != pharmacy.PermAccountsPayment && perm != pharmacy.PermAccountsAdjust && perm != iam.PermAssignmentManage && perm != workforce.PermLoginLinkManage && perm != workforce.PermIdentityChecksManage && perm != workforce.PermIdentityChecksReview {

				t.Errorf("module %q guards a route with %q, held by tenant_admin only; declare the role that needs it", m.Name(), perm)
			}
		}
	}
}

// approvedPermissionMatrix is the independently-authored ground truth for
// the role -> permission mapping, transcribed by hand from the design
// spec's "System roles" table
// (docs/superpowers/specs/2026-08-11-hms-authorization-design.md) crossed
// with the mapping actually implemented, as recorded in
// .superpowers/sdd/2026-08-11-hms-authorization/task-4-report.md. The spec
// table predates pharmacy.medication.write, which the Task 4 mapping adds
// (pharmacist-only); this literal uses the implemented set.
//
// Deliberately NOT derived from platform.GrantsFor: TestPermissionMatrix's
// own ground truth (expectedPermissions) calls that same function, so a
// role swapped between two roles in a module's Permissions() would change
// both the tuples written and the expected set identically and stay
// green. This literal is the independent oracle that catches exactly that
// bug class — a role mapping change must be a deliberate, reviewable edit
// here.
var approvedPermissionMatrix = map[authz.Permission][]authz.Role{
	supply.PermSupplierConnectionSelect:             {authz.RoleTenantAdmin},
	supply.PermSupplierConnectionRead:               {authz.RoleTenantAdmin},
	supply.PermSupplierConnectionConfigure:          {authz.RoleTenantAdmin},
	supply.PermSupplierTransmissionRead:             {authz.RoleTenantAdmin},
	supply.PermSupplierTransmissionPrepare:          {authz.RoleTenantAdmin},
	practitioner.PermRegistrationVerify:             {authz.RoleTenantAdmin},
	practitioner.PermRegistrationVerificationRevoke: {authz.RoleTenantAdmin},
	practitioner.PermRegistrationPolicyManage:       {authz.RoleTenantAdmin},
	practitioner.PermRegistrationPolicyRead:         {authz.RoleTenantAdmin},
	practitioner.PermQualificationReview:            {authz.RoleTenantAdmin},
	practitioner.PermSpecialtyManage:                {authz.RoleTenantAdmin},
	practitioner.PermRegistrationReview:             {authz.RoleTenantAdmin},
	practitioner.PermRecordManage:                   {authz.RoleTenantAdmin},
	practitioner.PermRecordRead:                     {authz.RoleTenantAdmin},
	practitioner.PermStewardManage:                  {authz.RoleTenantAdmin},
	practitioner.PermEvidenceManage:                 {authz.RoleTenantAdmin},
	practitioner.PermEvidenceRead:                   {authz.RoleTenantAdmin},

	iam.PermGovernanceManage:             {authz.RoleTenantAdmin},
	iam.PermGovernanceRead:               {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	iam.PermGovernanceReview:             {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	supply.PermStockFulfil:               {authz.RoleTenantAdmin},
	supply.PermReceivingResponse:         {authz.RoleTenantAdmin},
	supply.PermGoodsReceiptRead:          {authz.RoleTenantAdmin},
	supply.PermGoodsReceiptRecord:        {authz.RoleTenantAdmin},
	supply.PermGoodsReceiptReview:        {authz.RoleTenantAdmin},
	pharmacy.PermStockFulfil:             {authz.RoleTenantAdmin},
	pharmacy.PermHospitalFulfilmentUse:   {authz.RoleTenantAdmin},
	pharmacy.PermHospitalReceivingUse:    {authz.RoleTenantAdmin},
	pharmacy.PermHospitalReceivingReview: {authz.RoleTenantAdmin},

	iam.PermSupplierGrantRead:        {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RolePharmacyOwner},
	iam.PermSupplierGrantPrepare:     {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RolePharmacyOwner},
	iam.PermSupplierGrantReview:      {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RolePharmacyOwner},
	iam.PermSupplierGrantAccept:      {authz.RoleTenantAdmin},
	iam.PermSupplierGrantInbox:       {authz.RoleTenantAdmin},
	authz.PartnerCatalogueRead:       {authz.RoleTenantAdmin},
	authz.PartnerShipmentRead:        {authz.RoleTenantAdmin},
	authz.PartnerInvoiceRead:         {authz.RoleTenantAdmin},
	pharmacy.PermTradingScopeRead:    {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermTradingScopePrepare: {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermTradingScopeReview:  {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	supply.PermRelationshipRead:      {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor, authz.RolePharmacyOwner},
	supply.PermRelationshipPrepare:   {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RolePharmacyOwner},
	supply.PermRelationshipReview:    {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyCompliance, authz.RolePharmacyOwner},

	iam.PermPartnerGroupMemberRead:    {authz.RoleTenantAdmin},
	iam.PermPartnerGroupMemberPrepare: {authz.RoleTenantAdmin},
	iam.PermPartnerGroupMemberReview:  {authz.RoleTenantAdmin},
	authz.PartnerMemberSourceUse:      {authz.RoleTenantAdmin},

	organization.PermPostingChoicesRead: {authz.RoleTenantAdmin},
	authz.StaffPostingSourceUse:         {authz.RoleTenantAdmin},
	pharmacy.PermStaffBindingRead:       {authz.RoleTenantAdmin},
	pharmacy.PermStaffBindingPrepare:    {authz.RoleTenantAdmin},
	pharmacy.PermStaffBindingReview:     {authz.RoleTenantAdmin},
	authz.PurchaseOrderActorUse:         {authz.RoleTenantAdmin},
	authz.StocktakeActorUse:             {authz.RoleTenantAdmin},
	authz.WardIndentActorUse:            {authz.RoleTenantAdmin},
	authz.StaffActorUse:                 {authz.RoleTenantAdmin},
	organization.PermStructureRead:      {authz.RoleTenantAdmin},
	organization.PermStructureManage:    {authz.RoleTenantAdmin},
	privacy.PermOfficerManage:           {authz.RoleTenantAdmin},
	privacy.PermDeadlineManage:          {authz.RoleTenantAdmin},
	mediconnect.PermNoticeManage:        {authz.RoleTenantAdmin},
	emergency.PermBaseRead:              {authz.RoleTenantAdmin, authz.RoleEmergencyDispatcher, authz.RoleEmergencySupervisor, authz.RoleDoctor},
	// Receiving configuration/delegation is admin-only; operational authority
	// additionally requires independently verified campus grants (receiving ADR).
	emergency.PermReceivingManage:   {authz.RoleTenantAdmin},
	emergency.PermReceivingRead:     {authz.RoleTenantAdmin, authz.RoleEmergencyReceiver},
	emergency.PermReceivingAct:      {authz.RoleTenantAdmin, authz.RoleEmergencyReceiver},
	emergency.PermCrewRead:          {authz.RoleTenantAdmin, authz.RoleEmergencyCrew},
	emergency.PermCrewAct:           {authz.RoleTenantAdmin, authz.RoleEmergencyCrew},
	emergency.PermDispatchManage:    {authz.RoleTenantAdmin, authz.RoleEmergencyDispatcher, authz.RoleEmergencySupervisor},
	emergency.PermBaseManage:        {authz.RoleTenantAdmin},
	emergency.PermClinicalManage:    {authz.RoleTenantAdmin},
	emergency.PermCaseAssess:        {authz.RoleTenantAdmin, authz.RoleDoctor},
	emergency.PermCaseRead:          {authz.RoleTenantAdmin, authz.RoleEmergencyDispatcher, authz.RoleEmergencySupervisor, authz.RoleDoctor},
	emergency.PermCaseIntake:        {authz.RoleTenantAdmin, authz.RoleEmergencyDispatcher, authz.RoleEmergencySupervisor},
	emergency.PermCaseClose:         {authz.RoleTenantAdmin, authz.RoleEmergencySupervisor},
	emergency.PermFleetRead:         {authz.RoleTenantAdmin, authz.RoleEmergencyDispatcher, authz.RoleEmergencySupervisor},
	emergency.PermFleetManage:       {authz.RoleTenantAdmin, authz.RoleEmergencySupervisor},
	emergency.PermFleetCheck:        {authz.RoleTenantAdmin, authz.RoleEmergencyDispatcher, authz.RoleEmergencySupervisor},
	supply.PermTerritoryRead:        {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyPurchasing, authz.RoleSupplyFinance, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor, authz.RoleSupplySales},
	supply.PermTerritoryWrite:       {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin},
	supply.PermOperatingRead:        {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyWarehouse, authz.RoleSupplyInventory, authz.RoleSupplyPicker, authz.RoleSupplyPacker, authz.RoleSupplyDispatcher, authz.RoleSupplyDriver, authz.RoleSupplyAuditor, authz.RoleSupplyRegulator},
	supply.PermPurchaseOrderRead:    {authz.RoleTenantAdmin},
	supply.PermPurchaseOrderPrepare: {authz.RoleTenantAdmin},
	supply.PermPurchaseOrderReview:  {authz.RoleTenantAdmin},
	supply.PermPurchaseOrderCancel:  {authz.RoleTenantAdmin},
	supply.PermSupplierOrderRead:    {authz.RoleTenantAdmin},
	supply.PermSupplierOrderAccept:  {authz.RoleTenantAdmin},
	supply.PermStockReview:          {authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyInventory, authz.RoleTenantAdmin},
	supply.PermOperatingWrite:       {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyInventory},
	supply.PermDeliveryRead:         {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyDispatcher, authz.RoleSupplyAuditor, authz.RoleSupplyRegulator},
	supply.PermDeliveryWrite:        {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyDispatcher},
	supply.PermDriverRead:           {authz.RoleTenantAdmin, authz.RoleSupplyDriver},
	supply.PermDriverAction:         {authz.RoleTenantAdmin, authz.RoleSupplyDriver},
	supply.PermSupportRead:          {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplySupport},
	supply.PermSupportManage:        {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin},
	supply.PermSupportRevoke:        {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplySupport},

	supply.PermBinRead:            {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor},
	supply.PermBinWrite:           {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing},
	supply.PermLicenseReview:      {authz.RoleTenantAdmin, authz.RoleSupplyCompliance},
	supply.PermLicenseSubmit:      {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyCompliance},
	supply.PermDirectoryRead:      {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyFinance, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor, authz.RoleSupplyWarehouse, authz.RoleSupplySales, authz.RoleSupplyInventory, authz.RoleSupplyPicker, authz.RoleSupplyPacker, authz.RoleSupplyDispatcher, authz.RoleSupplyDriver, authz.RoleSupplyRegulator, authz.RoleSupplySupport},
	supply.PermPartyRead:          {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyFinance, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor},
	supply.PermPartyWrite:         {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing},
	supply.PermOrganizationManage: {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner},
	supply.PermAccessManage:       {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner},
	supply.PermPremiseRead:        {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyFinance, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor},
	supply.PermPremiseWrite:       {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing},
	supply.PermEvidenceRead:       {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyFinance, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor},
	supply.PermEvidenceWrite:      {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyCompliance},
	supply.PermLicenseRead:        {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyFinance, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor},
	supply.PermLicenseWrite:       {authz.RoleTenantAdmin, authz.RoleSupplyAdmin, authz.RoleSupplyOwner, authz.RoleSupplyPurchasing, authz.RoleSupplyCompliance},

	workforce.PermHospitalManage:         {authz.RoleTenantAdmin},
	workforce.PermIndependentLoginManage: {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RolePharmacyOwner},
	workforce.PermIndependentLoginReview: {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyCompliance, authz.RolePharmacyOwner, authz.RoleGovernanceDelegate},
	iam.PermOperatingRead:                {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor, authz.RolePharmacyOwner},
	iam.PermOperatingPrepare:             {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RolePharmacyOwner},
	iam.PermOperatingReview:              {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyCompliance, authz.RolePharmacyOwner},
	iam.PermOperatingRevoke:              {authz.RoleTenantAdmin, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RolePharmacyOwner},
	workforce.PermSupplierManage:         {authz.RoleTenantAdmin},
	workforce.PermEnrollmentManage:       {authz.RoleTenantAdmin},
	// Reviewed account binding is administrative and grants no application access.
	workforce.PermLoginLinkManage:      {authz.RoleTenantAdmin},
	workforce.PermLoginLinkReview:      {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	workforce.PermCredentialReview:     {authz.RoleTenantAdmin},
	workforce.PermBenefitsView:         {authz.RoleTenantAdmin},
	workforce.PermBenefitsManage:       {authz.RoleTenantAdmin},
	workforce.PermBenefitsApprove:      {authz.RoleTenantAdmin},
	workforce.PermBenefitsExport:       {authz.RoleTenantAdmin},
	workforce.PermDocumentManage:       {authz.RoleTenantAdmin},
	workforce.PermMasterManage:         {authz.RoleTenantAdmin},
	workforce.PermRosterManage:         {authz.RoleTenantAdmin},
	workforce.PermRosterCorrect:        {authz.RoleTenantAdmin},
	workforce.PermLeaveConfigure:       {authz.RoleTenantAdmin},
	workforce.PermLeaveAllocate:        {authz.RoleTenantAdmin},
	workforce.PermLeaveCorrect:         {authz.RoleTenantAdmin},
	workforce.PermLeaveRequest:         {authz.RoleTenantAdmin},
	workforce.PermIdentityChecksManage: {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	workforce.PermIdentityChecksReview: {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	// Posting review requires separately approved scoped assignments, never a legacy staff role.
	workforce.PermPostingProposalRead:      {authz.RoleTenantAdmin},
	workforce.PermPostingSubmit:            {authz.RoleTenantAdmin},
	workforce.PermPostingReview:            {authz.RoleTenantAdmin},
	workforce.PermPostingManagementReview:  {authz.RoleTenantAdmin},
	workforce.PermPostingCutoff:            {authz.RoleTenantAdmin}, // ADR-0058: independently assigned cutoff authority, not a legacy business role.
	workforce.PermPostingRead:              {authz.RoleTenantAdmin},
	workforce.PermPostingPrepare:           {authz.RoleTenantAdmin}, // Draft preparation only; exact hospital reader/manager remains required.
	workforce.PermEmploymentPrepare:        {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	workforce.PermEmploymentReview:         {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	workforce.PermEmploymentActivate:       {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	workforce.PermLeaveApprove:             {authz.RoleTenantAdmin},
	workforce.PermDutyRequest:              {authz.RoleTenantAdmin},
	workforce.PermDutyApprove:              {authz.RoleTenantAdmin},
	workforce.PermOvertimeConfigure:        {authz.RoleTenantAdmin},
	workforce.PermOvertimeRequest:          {authz.RoleTenantAdmin},
	workforce.PermOvertimeApprove:          {authz.RoleTenantAdmin},
	workforce.PermAttendanceConfigure:      {authz.RoleTenantAdmin},
	workforce.PermAttendanceRecord:         {authz.RoleTenantAdmin},
	workforce.PermAttendanceCorrect:        {authz.RoleTenantAdmin},
	workforce.PermAttendanceApprove:        {authz.RoleTenantAdmin},
	workforce.PermAttendanceFinalise:       {authz.RoleTenantAdmin},
	workforce.PermPayrollConfigure:         {authz.RoleTenantAdmin},
	workforce.PermPayrollView:              {authz.RoleTenantAdmin},
	workforce.PermPayrollApprove:           {authz.RoleTenantAdmin},
	workforce.PermPayrollIdentifiersReveal: {authz.RoleTenantAdmin},
	workspace.PermBrandingManage:           {authz.RoleTenantAdmin},
	workspace.PermCountryPolicyManage:      {authz.RoleTenantAdmin},
	workspace.PermCountryPolicyReview:      {authz.RoleSupplyCompliance, authz.RoleTenantAdmin},
	workspace.PermCountryPolicyRead:        {authz.RoleSupplyCompliance, authz.RoleSupplyAuditor, authz.RoleTenantAdmin},
	iam.PermGovernanceAssignmentManage:     {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	iam.PermGovernanceAssignmentReview:     {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	"iam.governance.operating.manage":      {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	"iam.governance.operating.review":      {authz.RoleTenantAdmin, authz.RoleGovernanceDelegate},
	iam.PermAssignmentReview:               {authz.RoleTenantAdmin},
	iam.PermAssignmentManage:               {authz.RoleTenantAdmin},
	iam.PermMemberManage:                   {authz.RoleTenantAdmin},
	iam.PermCredentialRevoke:               {authz.RoleTenantAdmin},

	drugmaster.PermCatalogueRead:        {authz.RoleDoctor, authz.RoleNurse, authz.RolePharmacist, authz.RoleTenantAdmin},
	drugmaster.PermStockReferenceRead:   {authz.RolePharmacist, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing, authz.RolePharmacyInventory, authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyPurchasing, authz.RoleSupplyInventory, authz.RoleSupplyWarehouse, authz.RoleSupplyCompliance, authz.RoleSupplyAuditor, authz.RoleSupplyRegulator, authz.RoleTenantAdmin},
	medicore.PermVisitCreate:            {authz.RoleDoctor, authz.RoleTenantAdmin},
	medicore.PermVisitRead:              {authz.RoleDoctor, authz.RoleNurse, authz.RoleTenantAdmin},
	medicore.PermVisitUpdate:            {authz.RoleDoctor, authz.RoleNurse, authz.RoleTenantAdmin},
	medicore.PermAccessManage:           {authz.RoleTenantAdmin},
	medicore.PermBedConfigure:           {authz.RoleTenantAdmin},
	billing.PermAccessManage:            {authz.RoleTenantAdmin},
	billing.PermRateManage:              {authz.RoleTenantAdmin},
	billing.PermBillIssue:               {authz.RoleReceptionist, authz.RoleTenantAdmin},
	billing.PermCashCollect:             {authz.RoleReceptionist, authz.RoleTenantAdmin},
	billing.PermCounterManage:           {authz.RoleTenantAdmin},
	billing.PermShiftAuthorise:          {authz.RoleTenantAdmin},
	billing.PermCollectionRead:          {authz.RoleTenantAdmin},
	billing.PermTaxManage:               {authz.RoleTenantAdmin},
	billing.PermDiscountManage:          {authz.RoleTenantAdmin},
	billing.PermDiscountApprove:         {authz.RoleTenantAdmin},
	billing.PermAccountRead:             {authz.RoleNurse, authz.RoleReceptionist, authz.RoleTenantAdmin},
	medicore.PermAdmissionManage:        {authz.RoleNurse, authz.RoleReceptionist, authz.RoleTenantAdmin},
	medicore.PermDischargeOrder:         {authz.RoleDoctor, authz.RoleTenantAdmin},
	medicore.PermAllergyRead:            {authz.RoleDoctor, authz.RoleNurse, authz.RoleTenantAdmin},
	medicore.PermAllergyRecord:          {authz.RoleDoctor, authz.RoleNurse, authz.RoleTenantAdmin},
	medicore.PermObservationRead:        {authz.RoleDoctor, authz.RoleNurse, authz.RoleTenantAdmin},
	medicore.PermObservationRecord:      {authz.RoleDoctor, authz.RoleNurse, authz.RoleTenantAdmin},
	pharmacy.PermSupplierReturnRead:     {authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing},
	pharmacy.PermSupplierReturnPrepare:  {authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing},
	pharmacy.PermSupplierReturnDispatch: {authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing},
	pharmacy.PermAccountsRead:           {authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing},
	payments.PermAccountManage:          {authz.RoleTenantAdmin},
	pharmacy.PermAccountsWrite:          {authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing},
	pharmacy.PermAccountsPayment:        {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermAccountsAdjust:         {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermAccountsExport:         {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermStockRead:              {authz.RolePharmacist, authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing, authz.RolePharmacyInventory},
	pharmacy.PermStockReceive:           {authz.RolePharmacist, authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyInventory},
	pharmacy.PermStockQuarantine:        {authz.RolePharmacist, authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyInventory},
	pharmacy.PermStockCorrect:           {authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyInventory},
	pharmacy.PermAccessManage:           {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermTaxManage:              {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermLicenceManage:          {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermLicenceReview:          {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermLicenceEvidenceRead:    {authz.RoleTenantAdmin, authz.RolePharmacyOwner},
	pharmacy.PermScheduleDeclare:        {authz.RolePharmacist, authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	pharmacy.PermScheduleReview:         {authz.RolePharmacist, authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	// The owner answers for a request to lower a class; Helivanta decides it (#1681).
	pharmacy.PermScheduleCountersign: {authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	// Item categories (#988): declared and reviewed as schedule classes are.
	pharmacy.PermCategoryDeclare:      {authz.RolePharmacist, authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	pharmacy.PermCategoryReview:       {authz.RolePharmacist, authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	pharmacy.PermPriceControlDeclare:  {authz.RolePharmacist, authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	pharmacy.PermPriceControlReview:   {authz.RolePharmacist, authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	pharmacy.PermServiceChargeDeclare: {authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	pharmacy.PermServiceChargeReview:  {authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	pharmacy.PermStockRelease:         {authz.RolePharmacist, authz.RoleTenantAdmin},
	pharmacy.PermSaleCreate:           {authz.RolePharmacist, authz.RoleTenantAdmin},
	pharmacy.PermSaleRead:             {authz.RolePharmacist, authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	// The platform seeds tenant-admin coarsely; Stocktake still requires reviewed outlet duties and current Staff.
	pharmacy.PermStocktakeRead:   {authz.RoleTenantAdmin},
	pharmacy.PermStocktakeCount:  {authz.RoleTenantAdmin},
	pharmacy.PermStocktakeReview: {authz.RoleTenantAdmin},
	// Ward indents likewise need a department-scoped assignment and current Staff.
	pharmacy.PermIndentRead:         {authz.RoleTenantAdmin},
	pharmacy.PermIndentRaise:        {authz.RoleTenantAdmin},
	pharmacy.PermIndentFulfil:       {authz.RolePharmacist, authz.RoleTenantAdmin},
	pharmacy.PermPrescriptionRecord: {authz.RolePharmacist, authz.RoleTenantAdmin},
	pharmacy.PermPrescriptionRead:   {authz.RolePharmacist, authz.RoleTenantAdmin},
	pharmacy.PermSaleDiscount:       {authz.RoleTenantAdmin},
	pharmacy.PermDiscountManage:     {authz.RolePharmacyOwner, authz.RoleTenantAdmin},
	pharmacy.PermSaleReturn:         {authz.RolePharmacist, authz.RoleTenantAdmin},
	pharmacy.PermCatalogueRead:      {authz.RolePharmacist, authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing, authz.RolePharmacyInventory},
	pharmacy.PermCatalogueWrite:     {authz.RolePharmacist, authz.RoleTenantAdmin, authz.RolePharmacyOwner, authz.RolePharmacyPurchasing},
	pharmacy.PermMedicationWrite:    {authz.RolePharmacist, authz.RoleTenantAdmin},
	pharmacy.PermMedicationRead:     {authz.RolePharmacist, authz.RoleTenantAdmin},
	pharmacy.PermDispenseRead:       {authz.RolePharmacist, authz.RoleDoctor, authz.RoleTenantAdmin},
	pharmacy.PermDispenseFulfil:     {authz.RolePharmacist, authz.RoleTenantAdmin},

	lab.PermOrderRead:   {authz.RoleLabTech, authz.RoleDoctor, authz.RoleTenantAdmin},
	lab.PermOrderFulfil: {authz.RoleLabTech, authz.RoleTenantAdmin},

	patientmaster.PermPatientRead: {
		authz.RoleReceptionist, authz.RoleDoctor, authz.RoleNurse,
		authz.RolePharmacist, authz.RoleLabTech, authz.RoleTenantAdmin,
	},
	patientmaster.PermPatientRegister:           {authz.RoleReceptionist, authz.RoleTenantAdmin},
	patientmaster.PermPatientAccessManage:       {authz.RoleTenantAdmin},
	patientmaster.PermRegistrationReplay:        {authz.RoleTenantAdmin},
	patientmaster.PermConsentAuthorityReview:    {authz.RoleTenantAdmin},
	patientmaster.PermProxyAuthorityReview:      {authz.RoleTenantAdmin},
	patientmaster.PermSharingNoticeReview:       {authz.RoleTenantAdmin},
	patientmaster.PermSharingRecipientReview:    {authz.RoleTenantAdmin},
	patientmaster.PermPharmacyAffiliationReview: {authz.RoleTenantAdmin},
	patientmaster.PermPharmacyLookup:            {authz.RolePharmacist, authz.RoleTenantAdmin},
}

// TestDeclaredPermissionsMatchTheApprovedMatrix is the independent-oracle
// half of the phase gate: it asserts platform.GrantsFor produces exactly
// approvedPermissionMatrix — same permissions, same roles per permission,
// no extras, no omissions. Unlike TestPermissionMatrix (which proves the
// tuple-write/resolve/tenant-scope plumbing works, using GrantsFor as its
// own ground truth), this test is the only one that can catch a module
// declaring the wrong role for a permission, because its expected table
// is hand-authored from the approved design rather than computed from the
// code under test.
func TestDeclaredPermissionsMatchTheApprovedMatrix(t *testing.T) {
	reg := registry(t)
	grants, err := platform.GrantsFor(reg)
	require.NoError(t, err)
	actual := map[authz.Permission][]authz.Role{}
	for _, g := range grants {
		actual[g.Permission] = g.Roles
	}

	require.Equal(t, len(approvedPermissionMatrix), len(actual),
		"declared permission count must match the approved matrix exactly (no extras, no omissions)")

	for perm, wantRoles := range approvedPermissionMatrix {
		gotRoles, ok := actual[perm]
		require.Truef(t, ok, "approved matrix expects permission %q but GrantsFor does not produce it", perm)
		require.ElementsMatchf(t, wantRoles, gotRoles, "permission %q: role mismatch (want %v, got %v)", perm, wantRoles, gotRoles)
	}
}

// Professional registry administration still requires its independent steward gates;
// these permissions establish no clinical operating authority.
func professionalRegistryAdministration(perm authz.Permission) bool {
	switch perm {
	case practitioner.PermRegistrationVerify, practitioner.PermRegistrationVerificationRevoke, practitioner.PermRegistrationPolicyManage, practitioner.PermRegistrationPolicyRead, practitioner.PermQualificationReview, practitioner.PermSpecialtyManage, practitioner.PermRegistrationReview, practitioner.PermRecordManage, practitioner.PermRecordRead, practitioner.PermStewardManage, practitioner.PermEvidenceManage, practitioner.PermEvidenceRead:
		return true
	default:
		return false
	}
}
