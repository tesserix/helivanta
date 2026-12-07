// Package workforce owns hospital-local staff directories and explicit access.
package workforce

import (
	_ "embed"
	workforcecontract "github.com/tesserix/helivanta/internal/modules/workforce/contract"

	"github.com/gin-gonic/gin"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const PermHospitalManage authz.Permission = "workforce.hospital.manage"
const PermEnrollmentManage authz.Permission = "workforce.enrollment.manage"
const PermPostingRead authz.Permission = "workforce.posting.read"
const PermPostingPrepare authz.Permission = "workforce.posting.prepare"
const PermEmploymentPrepare authz.Permission = "workforce.employment.prepare"
const PermEmploymentReview authz.Permission = "workforce.employment.review"
const PermEmploymentActivate authz.Permission = "workforce.employment.activate"
const PermDocumentManage authz.Permission = "workforce.documents.manage"
const PermLoginLinkManage authz.Permission = "workforce.login_links.manage"
const PermLoginLinkReview authz.Permission = "workforce.login_links.review"
const LoginLinkChanged = workforcecontract.SubjectLoginLinkChanged

//go:embed login_links.sql
var loginLinksSchema string

//go:embed login_link_provisional.sql
var loginLinkProvisionalSchema string

//go:embed scoped_leave.sql
var scopedLeaveSchema string

//go:embed leave_routing.sql
var leaveRoutingSchema string

// PermCredentialReview decides credential validity reviews; a proposer can never decide their own.
const PermCredentialReview authz.Permission = "workforce.credentials.review"
const PermBenefitsView authz.Permission = "workforce.benefits.view"
const PermBenefitsManage authz.Permission = "workforce.benefits.manage"
const PermBenefitsApprove authz.Permission = "workforce.benefits.approve"

// PermBenefitsExport generates coverage files; no other benefits permission implies it.
const PermBenefitsExport authz.Permission = "workforce.benefits.export"
const PermRosterManage authz.Permission = "workforce.roster.manage"

// PermRosterCorrect reopens a frozen roster; it is separate so publication and correction can be held by different people.
const PermRosterCorrect authz.Permission = "workforce.roster.correct"
const RosterConfigChanged = workforcecontract.SubjectRosterConfigChanged
const DocumentScanRequested = workforcecontract.SubjectDocumentScanRequested
const DocumentChanged = workforcecontract.SubjectDocumentChanged
const ShiftChanged = workforcecontract.SubjectShiftChanged
const RosterSettingsChanged = workforcecontract.SubjectRosterSettingsChanged
const StaffRosterAssignmentChanged = workforcecontract.SubjectStaffRosterAssignmentChanged
const RosterChanged = workforcecontract.SubjectRosterChanged

// PermLeaveConfigure governs leave types, holiday calendars and structures; balances and approvals use their own permissions.
const PermLeaveConfigure authz.Permission = "workforce.leave.configure"
const LeaveConfigChanged = workforcecontract.SubjectLeaveConfigChanged
const SalaryConfigChanged = workforcecontract.SubjectSalaryConfigChanged
const StatutoryRuleChanged = workforcecontract.SubjectStatutoryRuleChanged
const SalaryAssignmentChanged = workforcecontract.SubjectSalaryAssignmentChanged
const TaxRegimeChanged = workforcecontract.SubjectTaxRegimeChanged
const StaffIdentifiersChanged = workforcecontract.SubjectStaffIdentifiersChanged
const StaffIdentifierRevealed = workforcecontract.SubjectStaffIdentifierRevealed
const TaxDeclarationChanged = workforcecontract.SubjectTaxDeclarationChanged
const TaxDeclarationPartyRevealed = workforcecontract.SubjectTaxDeclarationPartyRevealed
const CredentialReviewChanged = workforcecontract.SubjectCredentialReviewChanged
const CredentialValidityChanged = workforcecontract.SubjectCredentialValidityChanged
const CredentialReminderPolicyChanged = workforcecontract.SubjectCredentialReminderPolicyChanged
const CredentialReminderChanged = workforcecontract.SubjectCredentialReminderChanged
const BenefitPlanChanged = workforcecontract.SubjectBenefitPlanChanged
const DependentChanged = workforcecontract.SubjectDependentChanged
const BenefitEnrollmentChanged = workforcecontract.SubjectBenefitEnrollmentChanged

// PermLeaveAllocate assigns structures and posts or closes leave years; PermLeaveCorrect is held apart for reasoned balance corrections.
const PermLeaveAllocate authz.Permission = "workforce.leave.allocate"
const PermLeaveCorrect authz.Permission = "workforce.leave.correct"
const StaffLeaveAssignmentChanged = workforcecontract.SubjectStaffLeaveAssignmentChanged
const LeaveLedgerChanged = workforcecontract.SubjectLeaveLedgerChanged

// PermLeaveRequest files and withdraws requests for staff; PermLeaveApprove decides and revokes them, never on the holder's own filing.
const PermLeaveRequest authz.Permission = "workforce.leave.request"
const PermLeaveApprove authz.Permission = "workforce.leave.approve"
const LeaveRequestChanged = workforcecontract.SubjectLeaveRequestChanged

// PermDutyRequest files and cancels duty exchanges; PermDutyApprove decides and revokes them, never on the holder's own filing.
const PermDutyRequest authz.Permission = "workforce.duty.request"
const PermDutyApprove authz.Permission = "workforce.duty.approve"
const DutyExchangeChanged = workforcecontract.SubjectDutyExchangeChanged

// PermOvertimeConfigure sets the hospital overtime limits; PermOvertimeRequest files and withdraws requests; PermOvertimeApprove decides and revokes them, never on the holder's own filing.
const PermOvertimeConfigure authz.Permission = "workforce.overtime.configure"
const PermOvertimeRequest authz.Permission = "workforce.overtime.request"
const PermOvertimeApprove authz.Permission = "workforce.overtime.approve"
const OvertimeSettingsChanged = workforcecontract.SubjectOvertimeSettingsChanged
const OvertimeChanged = workforcecontract.SubjectOvertimeChanged

// PermAttendanceConfigure sets the hospital attendance policy; PermAttendanceRecord records and voids manual punches and reads their reasons.
const PermAttendanceConfigure authz.Permission = "workforce.attendance.configure"
const PermAttendanceRecord authz.Permission = "workforce.attendance.record"
const AttendanceSettingsChanged = workforcecontract.SubjectAttendanceSettingsChanged
const AttendancePunchChanged = workforcecontract.SubjectAttendancePunchChanged

// PermAttendanceCorrect files and cancels punch corrections; PermAttendanceApprove decides them, never on the holder's own filing.
const PermAttendanceCorrect authz.Permission = "workforce.attendance.correct"
const PermAttendanceApprove authz.Permission = "workforce.attendance.approve"
const AttendanceCorrectionChanged = workforcecontract.SubjectAttendanceCorrectionChanged

// PermAttendanceFinalise finalises, recalculates and reopens timesheet periods.
const PermAttendanceFinalise authz.Permission = "workforce.attendance.finalise"
const AttendancePeriodChanged = workforcecontract.SubjectAttendancePeriodChanged

// PermPayrollConfigure writes salary heads and structures; PermPayrollView reads them and runs previews, since pay configuration is commercially sensitive.
const PermPayrollConfigure authz.Permission = "workforce.payroll.configure"
const PermPayrollView authz.Permission = "workforce.payroll.view"

// PermPayrollApprove decides statutory proposals and is never satisfied by the proposal's own author.
const PermPayrollApprove authz.Permission = "workforce.payroll.approve"

// PermPayrollIdentifiersReveal shows a full bank account, PAN or UAN; masked values only need PermPayrollView.
const PermPayrollIdentifiersReveal authz.Permission = "workforce.payroll.identifiers.reveal"

const PermMasterManage authz.Permission = "workforce.master.manage"
const EnrollmentChanged = workforcecontract.SubjectStaffEnrollmentChanged
const MasterChanged = workforcecontract.SubjectMasterChanged

//go:embed schema.sql
var schema string

//go:embed enrollment.sql
var enrollmentSchema string

//go:embed staff_code.sql
var staffCodeSchema string

//go:embed masters.sql
var mastersSchema string

//go:embed shifts.sql
var shiftsSchema string

//go:embed roster_config.sql
var rosterConfigSchema string

//go:embed roster_policy.sql
var rosterPolicySchema string

//go:embed documents.sql
var documentsSchema string

//go:embed document_worker.sql
var documentWorkerSchema string

//go:embed worker_outbox_scope.sql
var workerOutboxScopeSchema string

//go:embed rosters.sql
var rostersSchema string

//go:embed leave_setup.sql
var leaveSetupSchema string

//go:embed leave_ledger.sql
var leaveLedgerSchema string

//go:embed leave_requests.sql
var leaveRequestsSchema string

//go:embed leave_reports.sql
var leaveReportsSchema string

//go:embed duty_exchanges.sql
var dutyExchangesSchema string

//go:embed overtime.sql
var overtimeSchema string

//go:embed attendance.sql
var attendanceSchema string

//go:embed attendance_corrections.sql
var attendanceCorrectionsSchema string

//go:embed attendance_timesheets.sql
var attendanceTimesheetsSchema string

//go:embed salary_config.sql
var salaryConfigSchema string

//go:embed statutory_rules.sql
var statutoryRulesSchema string

//go:embed statutory_pt_lwf.sql
var statutoryPtLwfSchema string

//go:embed income_tax.sql
var incomeTaxSchema string

//go:embed salary_assignment.sql
var salaryAssignmentSchema string

//go:embed staff_identifiers.sql
var staffIdentifiersSchema string

//go:embed statutory_pt_periods.sql
var ptPeriodsSchema string

//go:embed income_tax_claims.sql
var incomeTaxClaimsSchema string

//go:embed tax_declarations.sql
var taxDeclarationsSchema string

//go:embed tax_declaration_evidence.sql
var taxDeclarationEvidenceSchema string

//go:embed credential_validity.sql
var credentialValiditySchema string

//go:embed credential_reminders.sql
var credentialRemindersSchema string

//go:embed roster_credential_clashes.sql
var rosterCredentialClashesSchema string

//go:embed benefits.sql
var benefitsSchema string

//go:embed benefit_evidence.sql
var benefitEvidenceSchema string

//go:embed qualification_masters.sql
var qualificationMastersSchema string

//go:embed document_recovery.sql
var documentRecoverySchema string

//go:embed document_classification.sql
var documentClassificationSchema string

//go:embed contact_masters.sql
var contactMastersSchema string

type Module struct{}

func New() *Module           { return &Module{} }
func (*Module) Name() string { return "workforce" }

//go:embed supervision.sql
var supervisionSchema string

//go:embed profile_masters.sql
var profileMastersSchema string

//go:embed identity_source.sql
var identitySourceSchema string

//go:embed identity_cases.sql
var identityCasesSchema string

//go:embed employment_periods.sql
var employmentPeriodsSchema string

//go:embed employment_evidence.sql
var employmentEvidenceSchema string

//go:embed employment_withdrawal.sql
var employmentWithdrawalSchema string

//go:embed hr_intake.sql
var hrIntakeSchema string

//go:embed person_reviews.sql
var personReviewsSchema string

//go:embed person_review_browse.sql
var personReviewBrowseSchema string

//go:embed person_review_selection.sql
var personReviewSelectionSchema string

//go:embed employment_document_provenance.sql
var employmentDocumentProvenanceSchema string

//go:embed employment_reviews.sql
var employmentReviewsSchema string

//go:embed employment_review_decisions.sql
var employmentReviewDecisionsSchema string

//go:embed employment_review_browse.sql
var employmentReviewBrowseSchema string

//go:embed employment_finding_selection.sql
var employmentFindingSelectionSchema string

//go:embed employment_generations.sql
var employmentGenerationsSchema string

//go:embed scoped_postings.sql
var scopedPostingsSchema string

//go:embed posting_proposals.sql
var postingProposalsSchema string

//go:embed posting_root_approvals.sql
var postingRootApprovalsSchema string

//go:embed posting_chain_approvals.sql
var postingChainApprovalsSchema string

//go:embed posting_approval_plans.sql
var postingApprovalPlansSchema string

//go:embed operating_selection_plans.sql
var operatingSelectionPlansSchema string

//go:embed staff_policy_plans.sql
var staffPolicyPlansSchema string

//go:embed staff_generic_plans.sql
var staffGenericPlansSchema string

//go:embed posting_supervisor_choices.sql
var postingSupervisorChoicesSchema string

//go:embed posting_supervision_intents.sql
var postingSupervisionIntentsSchema string

//go:embed posting_proposal_browse.sql
var postingProposalBrowseSchema string

//go:embed posting_drafts.sql
var postingDraftsSchema string

//go:embed posting_department_scope.sql
var postingDepartmentScopeSchema string

//go:embed establishment_kind.sql
var establishmentKindSchema string

//go:embed leave_department_scope.sql
var leaveDepartmentScopeSchema string

//go:embed pharmacy_staff_directory.sql
var pharmacyStaffDirectorySchema string

//go:embed pharmacy_enrollment.sql
var pharmacyEnrollmentSchema string

//go:embed pharmacy_documents.sql
var pharmacyDocumentsSchema string

//go:embed pharmacy_employment_periods.sql
var pharmacyEmploymentPeriodsSchema string

//go:embed pharmacy_credential_reviews.sql
var pharmacyCredentialReviewsSchema string

//go:embed credential_subject_independence.sql
var credentialSubjectIndependenceSchema string

//go:embed document_scanner_freshness.sql
var documentScannerFreshnessSchema string

//go:embed posting_cutoffs.sql
var postingCutoffsSchema string

//go:embed posting_lifecycle_reviews.sql
var postingLifecycleReviewsSchema string

//go:embed stocktake_actor_history.sql
var stocktakeActorHistorySchema string

//go:embed posting_source_use.sql
var postingSourceUseSchema string

func (*Module) Migrations() []tenantdb.Migration {
	return []tenantdb.Migration{{ID: "0001_workforce", SQL: schema}, {ID: "0002_workforce_enrollment", SQL: enrollmentSchema}, {ID: "0003_workforce_staff_code_casefold", SQL: staffCodeSchema}, {ID: "0004_workforce_hr_masters", SQL: mastersSchema}, {ID: "0005_workforce_shifts", SQL: shiftsSchema}, {ID: "0006_workforce_roster_config", SQL: rosterConfigSchema}, {ID: "0007_workforce_roster_policy", SQL: rosterPolicySchema}, {ID: "0007_workforce_documents", SQL: documentsSchema}, {ID: "0008_workforce_document_worker", SQL: documentWorkerSchema}, {ID: "0009_workforce_rosters", SQL: rostersSchema}, {ID: "0010_workforce_leave_setup", SQL: leaveSetupSchema}, {ID: "0011_workforce_leave_ledger", SQL: leaveLedgerSchema}, {ID: "0012_workforce_leave_requests", SQL: leaveRequestsSchema}, {ID: "0013_workforce_leave_reports", SQL: leaveReportsSchema}, {ID: "0014_workforce_duty_exchanges", SQL: dutyExchangesSchema}, {ID: "0015_workforce_overtime", SQL: overtimeSchema}, {ID: "0016_workforce_attendance", SQL: attendanceSchema}, {ID: "0017_workforce_attendance_corrections", SQL: attendanceCorrectionsSchema}, {ID: "0018_workforce_worker_outbox_scope", SQL: workerOutboxScopeSchema}, {ID: "0019_workforce_attendance_timesheets", SQL: attendanceTimesheetsSchema}, {ID: "0020_workforce_salary_config", SQL: salaryConfigSchema}, {ID: "0021_workforce_statutory_rules", SQL: statutoryRulesSchema}, {ID: "0022_workforce_statutory_pt_lwf", SQL: statutoryPtLwfSchema}, {ID: "0023_workforce_income_tax", SQL: incomeTaxSchema}, {ID: "0024_workforce_salary_assignment", SQL: salaryAssignmentSchema}, {ID: "0025_workforce_staff_identifiers", SQL: staffIdentifiersSchema}, {ID: "0026_workforce_pt_periods", SQL: ptPeriodsSchema}, {ID: "0027_workforce_income_tax_claims", SQL: incomeTaxClaimsSchema}, {ID: "0028_workforce_tax_declarations", SQL: taxDeclarationsSchema}, {ID: "0029_workforce_tax_declaration_evidence", SQL: taxDeclarationEvidenceSchema}, {ID: "0030_workforce_credential_validity", SQL: credentialValiditySchema}, {ID: "0031_workforce_credential_reminders", SQL: credentialRemindersSchema}, {ID: "0032_workforce_roster_credential_clashes", SQL: rosterCredentialClashesSchema}, {ID: "0033_workforce_benefits", SQL: benefitsSchema}, {ID: "0034_workforce_benefit_evidence", SQL: benefitEvidenceSchema}, {ID: "0035_workforce_login_links", SQL: loginLinksSchema}, {ID: "0036_workforce_scoped_leave", SQL: scopedLeaveSchema}, {ID: "0037_workforce_leave_review_discovery_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_login_links_review_discovery", Table: "workforce_login_links", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "subject"}, {Name: "status"}, {Name: "created_at", Descending: true}, {Name: "id", Descending: true}}}}}, {ID: "0038_workforce_leave_review_queue_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_leave_requests_review_queue", Table: "workforce_leave_requests", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "status"}, {Name: "created_at", Descending: true}, {Name: "id", Descending: true}}}}}, {ID: "0039_workforce_supervision", SQL: supervisionSchema}, {ID: "0040_workforce_profile_masters", SQL: profileMastersSchema}, {ID: "0041_workforce_profile_master_indexes", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_profile_language_ref_idx", Table: "workforce_enrollment_profile", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "preferred_language_revision_id"}}}, {Name: "workforce_profile_exit_reason_ref_idx", Table: "workforce_enrollment_profile", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "exit_reason_revision_id"}}}, {Name: "workforce_profile_contract_type_ref_idx", Table: "workforce_enrollment_profile", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "contract_type_revision_id"}}}}}, {ID: "0042_workforce_qualification_masters", SQL: qualificationMastersSchema}, {ID: "0043_workforce_qualification_master_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_qualification_master_ref_idx", Table: "workforce_enrollment_qualifications", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "qualification_revision_id"}}}}}, {ID: "0044_workforce_contact_masters", SQL: contactMastersSchema}, {ID: "0045_workforce_contact_master_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_contact_master_ref_idx", Table: "workforce_enrollment_emergency_contacts", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "relationship_revision_id"}}}}}, {ID: "0046_workforce_document_classification", SQL: documentClassificationSchema}, {ID: "0047_workforce_document_recovery", SQL: documentRecoverySchema}, {ID: "0048_workforce_identity_source", SQL: identitySourceSchema}, {ID: "0049_workforce_identity_cases", SQL: identityCasesSchema}, {ID: "0050_workforce_employment_period_drafts", SQL: employmentPeriodsSchema}, {ID: "0051_workforce_employment_evidence", SQL: employmentEvidenceSchema}, {ID: "0052_workforce_employment_withdrawal", SQL: employmentWithdrawalSchema}, {ID: "0053_workforce_hr_intake", SQL: hrIntakeSchema}, {ID: "0054_workforce_person_reviews", SQL: personReviewsSchema}, {ID: "0055_workforce_person_provenance_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_person_source_provenance", Table: "workforce_audit", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "resource_id"}, {Name: "action"}, {Name: "actor_subject"}}}}}, {ID: "0056_workforce_person_review_browse", SQL: personReviewBrowseSchema}, {ID: "0057_workforce_person_review_inbox_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_person_review_inbox", Table: "workforce_person_reviews", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "status"}, {Name: "created_at", Descending: true}, {Name: "id", Descending: true}}}}}, {ID: "0058_workforce_person_evidence_selection", SQL: personReviewSelectionSchema}, {ID: "0059_workforce_employment_document_provenance", SQL: employmentDocumentProvenanceSchema}, {ID: "0060_workforce_employment_review_submissions", SQL: employmentReviewsSchema}, {ID: "0061_workforce_employment_review_decisions", SQL: employmentReviewDecisionsSchema}, {ID: "0062_workforce_employment_review_browse", SQL: employmentReviewBrowseSchema}, {ID: "0063_workforce_employment_review_inbox_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_employment_review_inbox", Table: "workforce_employment_reviews", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "status"}, {Name: "created_at", Descending: true}, {Name: "id", Descending: true}}}}}, {ID: "0064_workforce_employment_finding_selection", SQL: employmentFindingSelectionSchema}, {ID: "0065_workforce_employment_finding_selection_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_employment_person_selection", Table: "workforce_person_reviews", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "staff_id"}, {Name: "status"}, {Name: "created_at", Descending: true}, {Name: "id", Descending: true}}}}}, {ID: "0066_workforce_employment_generations", SQL: employmentGenerationsSchema}, {ID: "0067_workforce_document_scanner_freshness", SQL: documentScannerFreshnessSchema}, {ID: "0069_workforce_organization_observations", SQL: organizationObservationsSchema}, {ID: "0070_workforce_department_links", SQL: departmentLinksSchema}, {ID: "0071_workforce_credential_subject_independence", SQL: credentialSubjectIndependenceSchema}, {ID: "0072_workforce_credential_subject_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_login_links_credential_subject", Table: "workforce_login_links", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "staff_id"}, {Name: "subject"}}}}}, {ID: "0073_workforce_posting_drafts", SQL: postingDraftsSchema}, {ID: "0074_workforce_scoped_postings", SQL: scopedPostingsSchema}, {ID: "0075_workforce_posting_proposals", SQL: postingProposalsSchema}, {ID: "0076_workforce_posting_proposal_browse", SQL: postingProposalBrowseSchema}, {ID: "0077_workforce_posting_proposal_inbox_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_posting_proposal_inbox", Table: "workforce_posting_proposals", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "status"}, {Name: "created_at", Descending: true}, {Name: "id", Descending: true}}}}}, {ID: "0078_workforce_leave_routing", SQL: leaveRoutingSchema}, {ID: "0079_workforce_posting_supervision_intents", SQL: postingSupervisionIntentsSchema}, {ID: "0080_workforce_posting_root_approvals", SQL: postingRootApprovalsSchema}, {ID: "0081_workforce_posting_chain_approvals", SQL: postingChainApprovalsSchema}, {ID: "0082_workforce_posting_supervisor_choices", SQL: postingSupervisorChoicesSchema}, {ID: "0083_workforce_posting_supervisor_choice_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_posting_supervisor_choice_order", Table: "workforce_posting_supervision_intents", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "kind"}, {Name: "created_at", Descending: true}, {Name: "proposal_id", Descending: true}}}}}, {ID: "0084_workforce_posting_cutoffs", SQL: postingCutoffsSchema}, {ID: "0085_workforce_posting_lifecycle_reviews", SQL: postingLifecycleReviewsSchema}, {ID: "0086_workforce_posting_source_use", SQL: postingSourceUseSchema}, {ID: "0087_workforce_department_posting_scope", SQL: postingDepartmentScopeSchema}, {ID: "0088_workforce_establishment_kind", SQL: establishmentKindSchema}, {ID: "0089_workforce_leave_department_scope", SQL: leaveDepartmentScopeSchema}, {ID: "0090_workforce_partner_group_scope", SQL: partnerGroupScopeSchema}, {ID: "0091_workforce_partner_member_candidates", SQL: partnerMemberCandidatesSchema}, {ID: "0092_workforce_pharmacy_staff_directory", SQL: pharmacyStaffDirectorySchema}, {ID: "0093_workforce_supplier_staff", SQL: supplierStaffSchema}, {ID: "0094_workforce_independent_identity", SQL: independentIdentitySchema}, {ID: "0095_workforce_pharmacy_enrollment", SQL: pharmacyEnrollmentSchema}, {ID: "0096_workforce_business_profile", SQL: businessProfileSchema}, {ID: "0097_workforce_hospital_names", SQL: hospitalNamesSchema}, {ID: "0098_workforce_pharmacy_documents", SQL: pharmacyDocumentsSchema}, {ID: "0099_workforce_pharmacy_employment_periods", SQL: pharmacyEmploymentPeriodsSchema}, {ID: "0100_workforce_pharmacy_credential_reviews", SQL: pharmacyCredentialReviewsSchema}, {ID: "0101_workforce_hospital_name_receipts", SQL: hospitalNameReceiptsSchema}, {ID: "0102_workforce_governance_topology", SQL: governanceTopologySchema}, {ID: "0103_workforce_login_review_authority", SQL: loginReviewAuthoritySchema}, {ID: "0104_workforce_person_review_authority", SQL: personReviewAuthoritySchema}, {ID: "0105_workforce_employment_review_authority", SQL: employmentReviewAuthoritySchema}, {ID: "0106_workforce_employment_activation_authority", SQL: employmentActivationAuthoritySchema}, {ID: "0107_workforce_employment_authority_inbox", SQL: employmentAuthorityInboxSchema}, {ID: "0108_workforce_employment_inbox_staff_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_employment_inbox_staff", Table: "workforce_employment_reviews", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "staff_id"}}}}}, {ID: "0109_workforce_employment_governance_findings", SQL: employmentGovernanceFindingsSchema}, {ID: "0110_workforce_employment_preparation", SQL: employmentPreparationSchema}, {ID: "0111_workforce_employment_preparation_receipt", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_employment_preparation_receipt", Table: "workforce_audit", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "resource_id"}, {Name: "action"}}}}}, {ID: "0112_workforce_employment_preparation_targets", SQL: employmentPreparationTargetsSchema}, {ID: "0113_workforce_employment_document_preparation", SQL: employmentDocumentPreparationSchema}, {ID: "0114_workforce_employment_binding_preparation", SQL: employmentBindingPreparationSchema}, {ID: "0115_workforce_finding_file_isolation", SQL: findingFileIsolationSchema}, {ID: "0116_workforce_operating_staff_choices", SQL: operatingStaffChoicesSchema}, {ID: "0117_workforce_posting_approval_plans", SQL: postingApprovalPlansSchema}, {ID: "0118_workforce_operating_selection_plans", SQL: operatingSelectionPlansSchema}, {ID: "0119_workforce_assignment_targets", SQL: assignmentTargetsSchema}, {ID: "0120_workforce_staff_policy_plans", SQL: staffPolicyPlansSchema}, {ID: "0121_workforce_staff_generic_plans", SQL: staffGenericPlansSchema}, {ID: "0122_workforce_stocktake_actor_history", SQL: stocktakeActorHistorySchema}, {ID: "0123_workforce_stocktake_actor_history_index", ConcurrentIndexes: []tenantdb.ConcurrentIndex{{Name: "workforce_stocktake_history_subject", Table: "workforce_login_links", Columns: []tenantdb.IndexColumn{{Name: "tenant_id"}, {Name: "hospital_id"}, {Name: "subject"}, {Name: "staff_id"}, {Name: "id"}}}}}, {ID: "0124_workforce_business_profiles", SQL: businessProfilesSchema}, {ID: "0125_workforce_login_link_provisional", SQL: loginLinkProvisionalSchema}, {ID: "0126_workforce_independent_provisional_links", SQL: independentProvisionalLinksSchema}}
}
func (*Module) Permissions() []authz.Grant {
	return []authz.Grant{{Permission: PermIndependentLoginManage, Roles: []authz.Role{authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RolePharmacyOwner}}, {Permission: PermIndependentLoginReview, Roles: []authz.Role{authz.RoleSupplyOwner, authz.RoleSupplyAdmin, authz.RoleSupplyCompliance, authz.RolePharmacyOwner, authz.RoleGovernanceDelegate}}, {Permission: PermSupplierManage}, {Permission: authz.PartnerMemberSourceUse}, {Permission: authz.StaffPostingSourceUse}, {Permission: authz.StaffActorUse}, {Permission: authz.PurchaseOrderActorUse}, {Permission: authz.StocktakeActorUse}, {Permission: authz.WardIndentActorUse}, {Permission: PermPostingProposalRead}, {Permission: PermPostingSubmit}, {Permission: PermPostingReview}, {Permission: PermPostingManagementReview}, {Permission: PermPostingCutoff}, {Permission: PermPostingRead}, {Permission: PermPostingPrepare}, {Permission: PermEmploymentPrepare, Roles: []authz.Role{authz.RoleGovernanceDelegate}}, {Permission: PermEmploymentActivate, Roles: []authz.Role{authz.RoleGovernanceDelegate}}, {Permission: PermEmploymentReview, Roles: []authz.Role{authz.RoleGovernanceDelegate}}, {Permission: PermIdentityChecksManage, Roles: []authz.Role{authz.RoleGovernanceDelegate}}, {Permission: PermIdentityChecksReview, Roles: []authz.Role{authz.RoleGovernanceDelegate}}, {Permission: PermLoginLinkManage}, {Permission: PermLoginLinkReview, Roles: []authz.Role{authz.RoleGovernanceDelegate}}, {Permission: PermHospitalManage}, {Permission: PermEnrollmentManage}, {Permission: PermDocumentManage}, {Permission: PermCredentialReview}, {Permission: PermMasterManage}, {Permission: PermRosterManage}, {Permission: PermRosterCorrect}, {Permission: PermLeaveConfigure}, {Permission: PermLeaveAllocate}, {Permission: PermLeaveCorrect}, {Permission: PermLeaveRequest}, {Permission: PermLeaveApprove}, {Permission: PermDutyRequest}, {Permission: PermDutyApprove}, {Permission: PermOvertimeConfigure}, {Permission: PermOvertimeRequest}, {Permission: PermOvertimeApprove}, {Permission: PermAttendanceConfigure}, {Permission: PermAttendanceRecord}, {Permission: PermAttendanceCorrect}, {Permission: PermAttendanceApprove}, {Permission: PermAttendanceFinalise}, {Permission: PermPayrollConfigure}, {Permission: PermPayrollView}, {Permission: PermPayrollApprove}, {Permission: PermPayrollIdentifiersReveal}, {Permission: PermBenefitsView}, {Permission: PermBenefitsManage}, {Permission: PermBenefitsApprove}, {Permission: PermBenefitsExport}}
}
func (*Module) Publishes() []string {
	return []string{workforcecontract.SubjectHospitalNamed, workforcecontract.SubjectIndependentLoginLinkChanged, workforcecontract.SubjectPartnerGroupHospitalScopeObserved, workforcecontract.SubjectPostingCutoffChanged, workforcecontract.SubjectPostingProposalChanged, workforcecontract.SubjectPostingDraftChanged, workforcecontract.SubjectDepartmentLinkRequested, workforcecontract.SubjectOrganizationHospitalObserved, workforcecontract.SubjectEmploymentReviewChanged, workforcecontract.SubjectPersonReviewChanged, workforcecontract.SubjectIdentityCaseChanged, workforcecontract.SubjectDocumentClassificationChanged, workforcecontract.SubjectAssignmentScopeVerified, workforcecontract.SubjectAssignmentGovernanceScopeVerified, LoginLinkChanged, EnrollmentChanged, MasterChanged, ShiftChanged, RosterConfigChanged, RosterSettingsChanged, StaffRosterAssignmentChanged, DocumentScanRequested, DocumentChanged, RosterChanged, LeaveConfigChanged, StaffLeaveAssignmentChanged, LeaveLedgerChanged, LeaveRequestChanged, DutyExchangeChanged, OvertimeSettingsChanged, OvertimeChanged, AttendanceSettingsChanged, AttendancePunchChanged, AttendanceCorrectionChanged, AttendancePeriodChanged, SalaryConfigChanged, StatutoryRuleChanged, SalaryAssignmentChanged, TaxRegimeChanged, StaffIdentifiersChanged, StaffIdentifierRevealed, TaxDeclarationChanged, TaxDeclarationPartyRevealed, CredentialReviewChanged, CredentialValidityChanged, CredentialReminderPolicyChanged, CredentialReminderChanged, BenefitPlanChanged, DependentChanged, BenefitEnrollmentChanged}
}
func (*Module) DirectedSubjects() []string    { return nil }
func (*Module) DirectedWriteTables() []string { return nil }
func (*Module) Consumers(deps platform.Deps) []events.Consumer {
	if deps.Workflows == nil {
		return []events.Consumer{partnerGroupHospitalScopeConsumer(deps.Bus), departmentLinkObservationConsumer(), assignmentScopeConsumer(deps.Bus), assignmentGovernanceScopeConsumer(deps.Bus), organizationReferenceConsumer(deps.Bus), hospitalNameReceiptConsumer()}
	}
	return []events.Consumer{partnerGroupHospitalScopeConsumer(deps.Bus), departmentLinkObservationConsumer(), assignmentScopeConsumer(deps.Bus), assignmentGovernanceScopeConsumer(deps.Bus), organizationReferenceConsumer(deps.Bus), hospitalNameReceiptConsumer(), DocumentScanConsumer(deps.Workflows), CredentialReminderConsumer(deps.Workflows)}
}
func (*Module) Broadcasts(platform.Deps) []events.Broadcast { return nil }

func (*Module) Routes(r *platform.Router, deps platform.Deps) {
	h := &handlers{staffMFARecovery: deps.StaffMFARecovery, staffLoginInvitations: deps.StaffLoginInvitations, governanceSources: deps.GovernanceSources, membership: deps.Membership, staffActors: deps.StaffActors, departmentReferences: deps.DepartmentReferences, departmentScopes: deps.DepartmentScopes, pharmacyEmployers: deps.PharmacyEmployers, supplierEmployers: deps.SupplierEmployers, employmentActivationEnabled: deps.EmploymentActivationEnabled, scopeAuthority: deps.ScopedAuthorizer, db: deps.DB, bus: deps.Bus, documents: deps.Documents, transit: deps.Transit, roles: deps.Roles, employmentEvidenceSlots: make(chan struct{}, maxEmploymentEvidenceDownloads)}
	platform.FilteredListRoute(r.Group("/workforce"), "/staff-actor-scopes", authz.Public, 20, h.staffActorScopeCandidates, h.authorizedStaffActorScopes)
	platform.FilteredListRoute(r.Group("/workforce"), "/leave-review-scopes", authz.Public, 20, h.leaveReviewScopeCandidates, h.authorizedLeaveReviewScopes)
	platform.FilteredListRoute(r.Group("/workforce"), "/hr-intake-scopes", authz.Public, 20, h.hrIntakeScopeCandidates, h.authorizedHRIntakeScopes)
	platform.FilteredListRoute(r.Group("/workforce"), "/employment-review-scopes", authz.Public, 20, h.employmentReviewScopeCandidates, h.authorizedEmploymentReviewScopes)
	platform.SealedFilteredListRoute(r.Group("/workforce"), "/employment-review-authority-scopes", authz.Public, 20, h.employmentAuthorityScopeCandidates, h.authorizedEmploymentAuthorityScopes)
	platform.SealedFilteredListRoute(r.Group("/workforce"), "/assignment-authority-scopes", authz.Public, 20, h.assignmentAuthorityScopeCandidates, h.authorizedAssignmentAuthorityScopes)
	platform.SealedFilteredListRoute(r.Group("/workforce"), "/operating-authority-scopes", authz.Public, 20, h.operatingAuthorityScopeCandidates, h.authorizedOperatingAuthorityScopes)
	platform.SealedFilteredQueryListRoute(r.Group("/workforce"), "/operating-governance-employers/:kind/:employer/staff-choices", authz.Public, "employer", []platform.QueryFilter{{Key: "status", Default: "active"}}, 20, h.listOperatingStaffChoices, func(_ *gin.Context, rows []operatingStaffChoiceRow) ([]operatingStaffChoiceRow, error) {
		return rows, nil
	}, "kind")
	platform.FilteredListRoute(r.Group("/workforce"), "/person-review-scopes", authz.Public, 20, h.personReviewScopeCandidates, h.authorizedPersonReviewScopes)
	platform.SealedFilteredListRoute(r.Group("/workforce"), "/person-review-authority-scopes", authz.Public, 20, h.personAuthorityScopeCandidates, h.authorizedPersonAuthorityScopes)
	platform.FilteredListRoute(r.Group("/workforce"), "/posting-scopes", authz.Public, 20, h.postingScopeCandidates, h.authorizedPostingScopes)
	platform.FilteredListRoute(r.Group("/workforce"), "/posting-review-scopes", authz.Public, 20, h.postingReviewScopeCandidates, h.authorizedPostingReviewScopes)
	platform.FilteredListRoute(r.Group("/workforce"), "/posting-cutoff-scopes", authz.Public, 20, h.postingCutoffScopeCandidates, h.authorizedPostingCutoffScopes)
	registerSupplierStaffRoutes(r, h)
	registerIndependentIdentityRoutes(r, h)
	registerStaffMFARecovery(r, h)
	r.Group("/workforce").GET("/workspace-context", authz.Public, h.workspaceContext)
	hospitals := r.Group("/workforce/hospitals")
	g := hospitals.Establishment(hospitalEstablishmentKind, hospitalEstablishmentKind, h.establishmentAdmission(hospitalEstablishmentKind))
	pharmacyFamily := r.Group("/workforce/pharmacies")
	pharmacies := pharmacyFamily.Establishment(pharmacyEstablishmentKind, pharmacyEstablishmentKind, h.establishmentAdmission(pharmacyEstablishmentKind))
	// Like the hospital list: tenant membership, then only pharmacies holding the caller's access row.
	platform.ListRoute(pharmacyFamily, "", authz.Public, h.listPharmacyStaffSources)
	pharmacies.PUT("/:pharmacy", PermHospitalManage, h.putPharmacyEmployer)
	pharmacies.GET("/:pharmacy", PermHospitalManage, h.getPharmacyEmployer)
	pharmacies.PUT("/:pharmacy/access/:subject", PermHospitalManage, h.putPharmacyAccess)
	pharmacies.DELETE("/:pharmacy/access/:subject", PermHospitalManage, h.deletePharmacyAccess)
	// As on the hospital family: tenant membership here, then the pharmacy access row inside the transaction (404 without it).
	platform.ListRoute(pharmacies, "/:pharmacy/staff", authz.Public, h.listPharmacyStaff)
	pharmacies.PUT("/:pharmacy/staff/:id", authz.Public, h.putPharmacyStaff)
	pharmacies.GET("/:pharmacy/staff/:id", authz.Public, h.getPharmacyStaff)
	// The enrollment permission here, then the pharmacy manager row inside the transaction (404 without it).
	pharmacies.GET("/:pharmacy/staff/:id/enrollment", PermEnrollmentManage, h.getPharmacyEnrollment)
	pharmacies.PUT("/:pharmacy/staff/:id/enrollment", PermEnrollmentManage, h.putPharmacyEnrollment)
	// The document permission here, then the pharmacy manager row inside the command (404 without it); no HR intake view.
	pharmacies.GET("/:pharmacy/staff/:id/document-records", PermDocumentManage, h.pharmacyDocumentRecords)
	platform.ListRoute(pharmacies, "/:pharmacy/staff/:id/documents", PermDocumentManage, h.listPharmacyDocuments)
	pharmacies.PUT("/:pharmacy/staff/:id/documents/:file", PermDocumentManage, h.putPharmacyDocument)
	pharmacies.PUT("/:pharmacy/staff/:id/documents/:file/content", PermDocumentManage, h.pharmacyDocumentFile((*handlers).receiveDocument))
	pharmacies.GET("/:pharmacy/staff/:id/documents/:file/content", PermDocumentManage, h.pharmacyDocumentFile((*handlers).sendDocument))
	pharmacies.PUT("/:pharmacy/staff/:id/documents/:file/revocation", PermDocumentManage, h.pharmacyDocumentFile((*handlers).withdrawDocument))
	pharmacies.PUT("/:pharmacy/staff/:id/documents/:file/retries/:attempt", PermDocumentManage, h.pharmacyDocumentFile((*handlers).requeueDocument))
	// enrollment permission here, then pharmacy manager row inside the command (404 without it); no HR intake fallback (ADR-0054 slice 4b).
	pharmacyPeriods := "/:pharmacy/staff/:id/employment-periods"
	pharmacyEvidence := pharmacyPeriods + "/:period/revisions/:version/evidence"
	pharmacies.GET("/:pharmacy/staff/:id/employment-source", PermEnrollmentManage, employmentRoute(h.pharmacyEmployment, employmentSource, pharmacyEmploymentPeriodSourceView))
	platform.ListRoute(pharmacies, pharmacyPeriods, PermEnrollmentManage, employmentListRoute(h.pharmacyEmploymentLifecycle, employmentPeriods, pharmacyEmploymentPeriodDraftView))
	pharmacies.PUT(pharmacyPeriods+"/:period", PermEnrollmentManage, employmentRoute(h.pharmacyEmployment, saveEmploymentPeriod, pharmacyEmploymentPeriodDraftView))
	pharmacies.GET(pharmacyPeriods+"/:period", PermEnrollmentManage, employmentRoute(h.pharmacyEmploymentLifecycle, employmentPeriod, pharmacyEmploymentPeriodDraftView))
	pharmacies.POST(pharmacyPeriods+"/:period/withdraw", PermEnrollmentManage, employmentRoute(h.pharmacyEmployment, withdrawEmploymentPeriod, pharmacyEmploymentPeriodDraftView))
	platform.ListRoute(pharmacies, pharmacyPeriods+"/:period/history", PermEnrollmentManage, employmentListRoute(h.pharmacyEmploymentLifecycle, employmentPeriodHistory, pharmacyEmploymentPeriodRevisionView))
	platform.ListRoute(pharmacies, pharmacyEvidence, PermEnrollmentManage, employmentListRoute(h.pharmacyEmploymentEvidence, employmentEvidenceList, pharmacyEmploymentEvidenceBindingView))
	pharmacies.PUT(pharmacyEvidence+"/:binding", PermEnrollmentManage, employmentRoute(h.pharmacyEmploymentEvidence, attachEmploymentEvidence, pharmacyEmploymentEvidenceBindingView))
	pharmacies.GET(pharmacyEvidence+"/:binding", PermEnrollmentManage, employmentRoute(h.pharmacyEmploymentEvidence, employmentEvidence, pharmacyEmploymentEvidenceBindingView))
	pharmacies.POST(pharmacyEvidence+"/:binding/withdraw", PermEnrollmentManage, employmentRoute(h.pharmacyEmploymentEvidence, withdrawEmploymentEvidence, pharmacyEmploymentEvidenceBindingView))
	platform.ListRoute(pharmacies, pharmacyEvidence+"/:binding/history", PermEnrollmentManage, employmentListRoute(h.pharmacyEmploymentEvidence, employmentEvidenceHistory, pharmacyEmploymentEvidenceRevisionView))
	pharmacies.GET(pharmacyEvidence+"/:binding/content", PermEnrollmentManage, h.downloadPharmacyEmploymentEvidence)
	pharmacyCredentials, pharmacyReviews := "/:pharmacy/staff/:id/credentials", "/:pharmacy/staff/:id/credentials/:credential/reviews"
	pharmacies.GET(pharmacyCredentials, PermEnrollmentManage, credentialRoute(h.pharmacyCredentials, h.listStaffCredentials))
	platform.ListRoute(pharmacies, pharmacyReviews, PermEnrollmentManage, credentialListRoute(h.pharmacyCredentials, h.credentialReviewHistory))
	pharmacies.PUT(pharmacyReviews+"/:review", PermEnrollmentManage, credentialRoute(h.pharmacyCredentials, h.putCredentialReview))
	pharmacies.POST(pharmacyReviews+"/:review/decision", PermCredentialReview, credentialRoute(h.pharmacyCredentials, h.decideCredentialReview))
	pharmacies.POST(pharmacyReviews+"/:review/withdraw", PermEnrollmentManage, credentialRoute(h.pharmacyCredentials, h.withdrawCredentialReview))
	platform.ListRoute(pharmacies, "/:pharmacy/hr/credentials", PermEnrollmentManage, credentialListRoute(h.pharmacyCredentials, h.credentialRegister))
	pharmacies.GET("/:pharmacy/hr/credential-reminder-policy", PermEnrollmentManage, credentialRoute(h.pharmacyCredentials, h.getReminderPolicy))
	pharmacies.PUT("/:pharmacy/hr/credential-reminder-policy", PermEnrollmentManage, credentialRoute(h.pharmacyCredentials, h.putReminderPolicy))
	platform.ListRoute(pharmacies, "/:pharmacy/hr/credential-reminders", PermEnrollmentManage, credentialListRoute(h.pharmacyCredentials, h.listCredentialReminders))
	pharmacies.POST("/:pharmacy/hr/credential-reminders/:reminder/acknowledgement", PermEnrollmentManage, credentialRoute(h.pharmacyCredentials, h.acknowledgeCredentialReminder))
	pharmacies.GET("/:pharmacy/hr/time-zone", PermEnrollmentManage, credentialRoute(h.pharmacyCredentials, h.getPharmacyTimeZone))
	pharmacies.PUT("/:pharmacy/hr/time-zone", PermEnrollmentManage, credentialRoute(h.pharmacyCredentials, h.putPharmacyTimeZone))
	platform.ScopedHospitalQueryListRoute(g, "/:hospital/posting-supervisor-choices", PermPostingRead, "hospital", "purpose", "", postingInboxLimit, h.listPostingSupervisorChoices)
	platform.HandlerScopedQueryListRoute(g, "/:hospital/department-team", PermPostingProposalRead, "hospital", []platform.QueryFilter{{Key: "department"}}, postingInboxLimit, h.listDepartmentTeam)
	platform.HandlerScopedQueryListRoute(g, "/:hospital/posting-proposal-inbox", PermPostingProposalRead, "hospital", []platform.QueryFilter{{Key: "status", Default: "pending"}, {Key: "department"}}, postingInboxLimit, h.listPostingProposalInbox)
	g.GETHandlerScoped("/:hospital/posting-staff/:id/posting-review-source", PermPostingProposalRead, "hospital", markScopedPosting, h.getPostingReviewSource)
	g.PUTScopedHospital("/:hospital/posting-staff/:id/posting-proposals/:proposal/cutoffs/commands/:command", PermPostingCutoff, "hospital", markScopedPosting, h.putPostingCutoff)
	g.GETScopedHospital("/:hospital/posting-staff/:id/posting-proposals/:proposal/cutoffs/commands/:command", PermPostingCutoff, "hospital", markScopedPosting, h.getPostingCutoffReceipt)
	g.GETScopedHospital("/:hospital/posting-staff/:id/posting-proposals/:proposal/cutoffs/context", PermPostingCutoff, "hospital", markScopedPosting, h.getPostingCutoffContext)
	platform.ScopedHospitalQueryListRoute(g, "/:hospital/posting-staff/:id/posting-proposals/:proposal/cutoffs/history", PermPostingCutoff, "hospital", "expected_revision_id", "", postingInboxLimit, func(c *gin.Context, page pagination.Params) ([]StaffPostingCutoff, error) {
		markScopedPosting(c)
		return h.listPostingCutoffHistory(c, page)
	})
	g.PUTScopedHospital("/:hospital/posting-staff/:id/posting-proposals/:proposal/commands/:command", PermPostingSubmit, "hospital", markScopedPosting, h.putPostingProposal)
	g.GETScopedHospital("/:hospital/posting-staff/:id/posting-proposals/:proposal/commands/:command", PermPostingProposalRead, "hospital", markScopedPosting, h.getPostingProposalReceipt)
	g.PUT("/:hospital/posting-staff/:id/posting-proposals/:proposal/transfers/:command", authz.Public, markScopedPosting, h.putPostingTransfer)
	g.PUT("/:hospital/posting-staff/:id/posting-proposals/:proposal/decisions/:command", authz.Public, markScopedPosting, h.putPostingProposalDecision)
	g.GET("/:hospital/posting-staff/:id/posting-proposals/:proposal/context", authz.Public, markScopedPosting, h.getPostingProposalContext)
	g.GETHandlerScoped("/:hospital/posting-staff/:id/posting-proposals/:proposal/decisions/:command", PermPostingProposalRead, "hospital", markScopedPosting, h.getPostingProposalReceipt)
	g.GETScopedHospital("/:hospital/posting-staff/:id/posting-proposals/:proposal", PermPostingProposalRead, "hospital", markScopedPosting, h.getPostingProposal)
	platform.ScopedHospitalListRoute(g, "/:hospital/posting-staff/:id/posting-proposals", PermPostingProposalRead, "hospital", func(c *gin.Context, params pagination.Params) ([]StaffPostingProposal, error) {
		markScopedPosting(c)
		return h.listPostingProposals(c, params)
	})
	platform.ScopedHospitalListRoute(g, "/:hospital/posting-staff/:id/posting-proposals/:proposal/history", PermPostingProposalRead, "hospital", func(c *gin.Context, params pagination.Params) ([]postingProposalHistory, error) {
		markScopedPosting(c)
		return h.postingProposalHistory(c, params)
	})
	platform.ScopedHospitalListRoute(g, "/:hospital/posting-targets", PermPostingRead, "hospital", h.listPostingTargets)
	g.GETScopedHospital("/:hospital/posting-staff/:id/posting-draft-source", PermPostingRead, "hospital", markScopedPosting, h.getPostingDraftSource)
	g.GETScopedHospital("/:hospital/posting-staff/:id/posting-drafts/:posting", PermPostingRead, "hospital", markScopedPosting, h.getPostingDraft)
	g.GETScopedHospital("/:hospital/posting-staff/:id/posting-drafts/:posting/commands/:command", PermPostingRead, "hospital", markScopedPosting, h.getPostingDraftReceipt)
	g.PUTScopedHospital("/:hospital/posting-staff/:id/posting-drafts/:posting/commands/:command", PermPostingPrepare, "hospital", markScopedPosting, h.putPostingDraft)
	platform.ScopedHospitalListRoute(g, "/:hospital/posting-staff/:id/posting-drafts", PermPostingRead, "hospital", func(c *gin.Context, params pagination.Params) ([]StaffPostingDraft, error) {
		markScopedPosting(c)
		return h.listPostingDrafts(c, params)
	})
	platform.ScopedHospitalListRoute(g, "/:hospital/posting-staff/:id/posting-drafts/:posting/history", PermPostingRead, "hospital", func(c *gin.Context, params pagination.Params) ([]postingDraftHistory, error) {
		markScopedPosting(c)
		return h.postingDraftHistory(c, params)
	})
	g.GET("/:hospital/staff/:id/posting-draft-source", PermPostingPrepare, h.getPostingDraftSource)
	g.PUT("/:hospital/staff/:id/posting-drafts/:posting/commands/:command", PermPostingPrepare, h.putPostingDraft)
	platform.ListRoute(g, "/:hospital/staff/:id/posting-drafts", PermPostingPrepare, h.listPostingDrafts)
	g.GET("/:hospital/staff/:id/posting-drafts/:posting", PermPostingPrepare, h.getPostingDraft)
	g.GET("/:hospital/staff/:id/posting-drafts/:posting/commands/:command", PermPostingPrepare, h.getPostingDraftReceipt)
	platform.ListRoute(g, "/:hospital/staff/:id/posting-drafts/:posting/history", PermPostingPrepare, h.postingDraftHistory)
	platform.SearchRoute(g, "/:hospital/person-review-targets/search", authz.Public, h.searchPersonReviewTargets)
	platform.FilteredListRoute(g, "/:hospital/staff/:id/employment-person-findings", authz.Public, 20, h.employmentFindingCandidates, h.authorizedEmploymentFindings)
	platform.SealedFilteredQueryListRoute(g, "/:hospital/staff/:id/employment-person-finding-options", authz.Public, "hospital", []platform.QueryFilter{{Key: "staff_version"}, {Key: "employment_epoch"}}, 20, h.governanceEmploymentFindingCandidates, h.authorizedGovernanceEmploymentFindings, "id")
	platform.ListRoute(g, "/:hospital/employment-review-inbox", authz.Public, h.listEmploymentReviewInbox)
	platform.SealedFilteredQueryListRoute(g, "/:hospital/employment-review-authority-inbox", authz.Public, "hospital", []platform.QueryFilter{{Key: "mode", Default: "review"}, {Key: "status", Default: "pending"}}, 50, h.listEmploymentAuthorityInbox, func(_ *gin.Context, rows []EmploymentReviewSummary) ([]EmploymentReviewSummary, error) {
		return rows, nil
	})
	platform.ListRoute(g, "/:hospital/person-review-inbox", authz.Public, h.listPersonReviewInbox)
	// The owner guards the union of current identity manager/reviewer assignments.
	g.GET("/:hospital/identity-staff/:id", authz.Public, h.getIdentitySource)
	platform.SearchRoute(g, "/:hospital/identity-staff/:id/person-review-evidence/search", authz.Public, h.searchPersonReviewEvidence)
	g.PUT("/:hospital/staff/:id/employment-reviews/:review", authz.Public, h.putEmploymentReview)
	g.GET("/:hospital/staff/:id/employment-reviews/:review", authz.Public, h.getEmploymentReview)
	g.GET("/:hospital/staff/:id/employment-reviews/:review/activation-source", authz.Public, h.getEmploymentActivationSource)
	g.PUT("/:hospital/staff/:id/employment-activations/:activation", authz.Public, h.putEmploymentActivation)
	platform.ListRoute(g, "/:hospital/staff/:id/employment-reviews/:review/history", authz.Public, h.listEmploymentReviewHistory)
	g.GET("/:hospital/staff/:id/employment-reviews/:review/evidence/:file/content", authz.Public, h.downloadEmploymentReviewEvidence)
	g.POST("/:hospital/staff/:id/employment-reviews/:review/decision", authz.Public, h.decideEmploymentReview)
	g.POST("/:hospital/staff/:id/employment-reviews/:review/withdrawal", authz.Public, h.withdrawEmploymentReview)
	g.POST("/:hospital/staff/:id/employment-reviews/:review/revocation", authz.Public, h.revokeEmploymentReview)
	g.PUT("/:hospital/staff/:id/person-reviews/:review", authz.Public, h.putPersonReview)
	g.GET("/:hospital/staff/:id/person-reviews/:review", authz.Public, h.getPersonReview)
	g.GET("/:hospital/staff/:id/person-reviews/:review/evidence/:file/content", authz.Public, h.downloadPersonReviewEvidence)
	g.POST("/:hospital/staff/:id/person-reviews/:review/decision", authz.Public, h.decidePersonReview)
	g.POST("/:hospital/staff/:id/person-reviews/:review/withdrawal", authz.Public, h.withdrawPersonReview)
	g.POST("/:hospital/staff/:id/person-reviews/:review/revocation", authz.Public, h.revokePersonReview)
	platform.ListRoute(g, "/:hospital/staff/:id/person-reviews/:review/history", authz.Public, h.personReviewHistory)
	g.PUT("/:hospital/identity-staff/:id/checks/:check", authz.Public, h.putIdentityCaseDraft)
	g.GET("/:hospital/identity-staff/:id/checks/:check", authz.Public, h.getIdentityCase)
	platform.ListRoute(g, "/:hospital/identity-staff/:id/checks", authz.Public, h.listIdentityCases)
	platform.ListRoute(g, "/:hospital/identity-staff/:id/checks/:check/history", authz.Public, h.identityCaseHistory)
	platform.ScopedHospitalListRoute(g, "/:hospital/leave-review-requests", PermLeaveApprove, "hospital", h.listLeaveReviewRequests)
	g.GETScopedHospital("/:hospital/staff/:id/leave-review-requests/:request", PermLeaveApprove, "hospital", h.getLeaveReviewRequest)
	platform.HandlerScopedFilteredQueryListRoute(g, "/:hospital/department-leave-review-requests", PermLeaveApprove, "hospital", []platform.QueryFilter{{Key: "department"}}, departmentLeaveQueueLimit, h.listDepartmentLeaveReviewRequests)
	g.GETHandlerScoped("/:hospital/staff/:id/department-leave-review-requests/:request", PermLeaveApprove, "hospital", h.getDepartmentLeaveReviewRequest)
	g.PUT("/:hospital/staff/:id/login-links/:link", PermLoginLinkManage, h.proposeLoginLink)
	g.POST("/:hospital/staff/:id/login-links/:link/decision", authz.Public, h.decideLoginLink)
	platform.ListRoute(g, "/:hospital/staff/:id/login-links", authz.Public, h.listLoginLinks)
	platform.ListRoute(g, "/:hospital/staff/:id/login-links/:link/history", authz.Public, h.loginLinkHistory)
	g.GET("/:hospital/insights", authz.Public, h.insights)
	platform.QueryListRoute(hospitals, "", authz.Public, []platform.QueryFilter{{Key: "business_profile"}}, h.listHospitals)
	g.PUT("/:hospital", PermHospitalManage, h.putHospital)
	g.GET("/:hospital", PermHospitalManage, h.getHospital)
	g.GET("/:hospital/business-profile", PermHospitalManage, h.getBusinessProfile)
	g.PUT("/:hospital/business-profile", PermHospitalManage, h.putBusinessProfile)
	g.PUT("/:hospital/access/:subject", PermHospitalManage, h.putAccess)
	g.DELETE("/:hospital/access/:subject", PermHospitalManage, h.deleteAccess)
	// Public still requires authentication and current tenant membership.
	// These handlers additionally check hospital grants inside the transaction.
	g.PUT("/:hospital/staff/:id", authz.Public, h.putStaff)
	g.GET("/:hospital/staff/:id", authz.Public, h.getStaff)
	g.GETScopedHospitalProjection("/:hospital/staff/:id/enrollment", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.getEnrollment)
	registerEmploymentPreparation(g, h)
	registerEmploymentPreparationDocuments(g, h)
	registerEmploymentPreparationBindings(g, h)
	g.GETScopedHospitalProjection("/:hospital/staff/:id/employment-source", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentRoute(h.hospitalEmployment, employmentSource, asIs[EmploymentPeriodSource]))
	evidencePath := "/:hospital/staff/:id/employment-periods/:period/revisions/:version/evidence"
	g.PUTScopedHospitalProjection(evidencePath+"/:binding", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentRoute(h.hospitalEmploymentEvidence, attachEmploymentEvidence, asIs[EmploymentEvidenceBinding]))
	g.POSTScopedHospitalProjection(evidencePath+"/:binding/withdraw", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentRoute(h.hospitalEmploymentEvidence, withdrawEmploymentEvidence, asIs[EmploymentEvidenceBinding]))
	g.GETScopedHospitalProjection(evidencePath+"/:binding", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentRoute(h.hospitalEmploymentEvidence, employmentEvidence, asIs[EmploymentEvidenceBinding]))
	g.GETScopedHospitalProjection(evidencePath+"/:binding/content", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.downloadEmploymentEvidence)
	platform.ScopedHospitalProjectionListRoute(g, evidencePath, PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentListRoute(h.hospitalEmploymentEvidence, employmentEvidenceList, asIs[EmploymentEvidenceBinding]))
	platform.ScopedHospitalProjectionListRoute(g, evidencePath+"/:binding/history", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentListRoute(h.hospitalEmploymentEvidence, employmentEvidenceHistory, asIs[employmentEvidenceRevision]))

	g.PUTScopedHospitalProjection("/:hospital/staff/:id/employment-periods/:period", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentRoute(h.hospitalEmployment, saveEmploymentPeriod, asIs[EmploymentPeriodDraft]))
	g.GETScopedHospitalProjection("/:hospital/staff/:id/employment-periods/:period", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentRoute(h.hospitalEmployment, employmentPeriod, asIs[EmploymentPeriodDraft]))
	g.POSTScopedHospitalProjection("/:hospital/staff/:id/employment-periods/:period/withdraw", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentRoute(h.hospitalEmployment, withdrawEmploymentPeriod, asIs[EmploymentPeriodDraft]))
	platform.ScopedHospitalProjectionListRoute(g, "/:hospital/staff/:id/employment-periods", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentListRoute(h.hospitalEmployment, employmentPeriods, asIs[EmploymentPeriodDraft]))
	platform.ScopedHospitalProjectionListRoute(g, "/:hospital/staff/:id/employment-periods/:period/history", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, employmentListRoute(h.hospitalEmployment, employmentPeriodHistory, asIs[employmentPeriodRevision]))
	g.GETScopedHospitalProjection("/:hospital/staff/:id/document-records", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.documentRecords)
	g.PUTScopedHospitalProjection("/:hospital/staff/:id/enrollment", PermEnrollmentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.putEnrollment)
	g.GETScopedHospitalProjection("/:hospital/staff/:id/documents/:file/classification", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.getDocumentClassification)
	g.PUTScopedHospitalProjection("/:hospital/staff/:id/documents/:file/classification", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.putDocumentClassification)
	platform.ScopedHospitalProjectionListRoute(g, "/:hospital/staff/:id/documents/:file/classification/history", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.documentClassificationHistory)
	g.PUTScopedHospitalProjection("/:hospital/staff/:id/documents/:file", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.putDocument)
	g.PUTScopedHospitalProjection("/:hospital/staff/:id/documents/:file/content", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.uploadDocument)
	g.GETScopedHospitalProjection("/:hospital/staff/:id/documents/:file/content", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.downloadDocument)
	g.PUTScopedHospitalProjection("/:hospital/staff/:id/documents/:file/revocation", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.revokeDocument)
	g.PUTScopedHospitalProjection("/:hospital/staff/:id/documents/:file/retries/:attempt", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.retryDocument)
	platform.ScopedHospitalProjectionListRoute(g, "/:hospital/staff/:id/documents", PermDocumentManage, "hospital", hrIntakeQuery, hrIntakeVersion, h.listDocuments)
	g.GET("/:hospital/staff/:id/credentials", PermEnrollmentManage, credentialRoute(h.hospitalCredentials, h.listStaffCredentials))
	platform.ListRoute(g, "/:hospital/staff/:id/credentials/:credential/reviews", PermEnrollmentManage, credentialListRoute(h.hospitalCredentials, h.credentialReviewHistory))
	g.PUT("/:hospital/staff/:id/credentials/:credential/reviews/:review", PermEnrollmentManage, credentialRoute(h.hospitalCredentials, h.putCredentialReview))
	g.POST("/:hospital/staff/:id/credentials/:credential/reviews/:review/decision", PermCredentialReview, credentialRoute(h.hospitalCredentials, h.decideCredentialReview))
	g.POST("/:hospital/staff/:id/credentials/:credential/reviews/:review/withdraw", PermEnrollmentManage, credentialRoute(h.hospitalCredentials, h.withdrawCredentialReview))
	platform.ListRoute(g, "/:hospital/hr/credentials", PermEnrollmentManage, credentialListRoute(h.hospitalCredentials, h.credentialRegister))
	platform.ListRoute(g, "/:hospital/hr/benefits/plans", PermBenefitsView, h.listBenefitPlans)
	g.PUT("/:hospital/hr/benefits/plans/:plan", PermBenefitsManage, h.putBenefitPlan)
	platform.ListRoute(g, "/:hospital/hr/benefits/plans/:plan/history", PermBenefitsView, h.benefitPlanHistory)
	g.GET("/:hospital/hr/benefits/coverage.csv", PermBenefitsExport, h.exportBenefitCoverage)
	platform.ListRoute(g, "/:hospital/staff/:id/dependents", PermBenefitsView, h.listDependents)
	g.PUT("/:hospital/staff/:id/dependents/:dependent", PermBenefitsManage, h.putDependent)
	platform.ListRoute(g, "/:hospital/staff/:id/dependents/:dependent/history", PermBenefitsView, h.dependentHistory)
	platform.ListRoute(g, "/:hospital/staff/:id/benefit-enrollments", PermBenefitsView, h.listBenefitEnrollments)
	platform.ListRoute(g, "/:hospital/staff/:id/benefit-enrollments/:enrollment/history", PermBenefitsView, h.benefitEnrollmentHistory)
	g.PUT("/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal", PermBenefitsManage, h.putBenefitProposal)
	g.POST("/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/decision", PermBenefitsApprove, h.decideBenefitProposal)
	g.POST("/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/withdraw", PermBenefitsManage, h.withdrawBenefitProposal)
	g.GET("/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/evidence", PermBenefitsView, h.listBenefitEvidence)
	g.PUT("/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/evidence/:file", PermBenefitsManage, h.putBenefitEvidence)
	g.PUT("/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/evidence/:file/content", PermBenefitsManage, h.uploadBenefitEvidence)
	g.PUT("/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/evidence/:file/retries/:attempt", PermBenefitsManage, h.retryBenefitEvidence)
	g.GET("/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/evidence/:file/content", PermBenefitsView, h.downloadBenefitEvidence)
	g.GET("/:hospital/hr/credential-reminder-policy", PermEnrollmentManage, credentialRoute(h.hospitalCredentials, h.getReminderPolicy))
	g.PUT("/:hospital/hr/credential-reminder-policy", PermEnrollmentManage, credentialRoute(h.hospitalCredentials, h.putReminderPolicy))
	platform.ListRoute(g, "/:hospital/hr/credential-reminders", PermEnrollmentManage, credentialListRoute(h.hospitalCredentials, h.listCredentialReminders))
	g.POST("/:hospital/hr/credential-reminders/:reminder/acknowledgement", PermEnrollmentManage, credentialRoute(h.hospitalCredentials, h.acknowledgeCredentialReminder))
	g.PUT("/:hospital/hr/roster-configs/:id", PermRosterManage, h.putRosterConfig)
	platform.ListRoute(g, "/:hospital/hr/roster-configs", authz.Public, h.listRosterConfigs)
	platform.ListRoute(g, "/:hospital/hr/roster-configs/:id/history", authz.Public, h.rosterConfigHistory)
	g.PUT("/:hospital/hr/leave-configs/:id", PermLeaveConfigure, h.putLeaveConfig)
	platform.ListRoute(g, "/:hospital/hr/leave-configs", authz.Public, h.listLeaveConfigs)
	platform.ListRoute(g, "/:hospital/hr/leave-configs/:id/history", authz.Public, h.leaveConfigHistory)
	g.GET("/:hospital/hr/leave-settings", authz.Public, h.getLeaveSettings)
	g.PUT("/:hospital/hr/leave-settings", PermLeaveConfigure, h.putLeaveSettings)
	g.GET("/:hospital/hr/leave-routing", authz.Public, h.getLeaveRouting)
	g.PUT("/:hospital/hr/leave-routing", PermLeaveConfigure, h.putLeaveRouting)
	platform.ListRoute(g, "/:hospital/hr/leave-assignments", authz.Public, h.listStaffLeaveAssignments)
	g.PUT("/:hospital/staff/:id/leave-assignment", PermLeaveAllocate, h.putStaffLeaveAssignment)
	platform.ListRoute(g, "/:hospital/staff/:id/leave-assignment/history", authz.Public, h.staffLeaveAssignmentHistory)
	platform.ListRoute(g, "/:hospital/hr/leave-years", authz.Public, h.listLeaveYears)
	g.PUT("/:hospital/hr/leave-years/:year", PermLeaveAllocate, h.putLeaveYear)
	g.POST("/:hospital/hr/leave-years/:year/postings", PermLeaveAllocate, h.postLeaveMonth)
	g.POST("/:hospital/hr/leave-years/:year/close", PermLeaveAllocate, h.closeLeaveYear)
	platform.ListRoute(g, "/:hospital/hr/leave-years/:year/runs", authz.Public, h.listLeaveRuns)
	platform.ListRoute(g, "/:hospital/hr/leave-balances", authz.Public, h.listLeaveBalances)
	g.GET("/:hospital/staff/:id/leave-balances", authz.Public, h.getStaffLeaveBalances)
	platform.ListRoute(g, "/:hospital/staff/:id/leave-ledger", authz.Public, h.staffLeaveLedger)
	g.PUT("/:hospital/staff/:id/leave-corrections/:entry", PermLeaveCorrect, h.putLeaveCorrection)
	platform.ListRoute(g, "/:hospital/hr/leave-requests", authz.Public, h.listLeaveRequests)
	g.PUT("/:hospital/staff/:id/leave-requests/:request", PermLeaveRequest, h.putLeaveRequest)
	g.GET("/:hospital/staff/:id/leave-requests/:request", authz.Public, h.getLeaveRequest)
	platform.ListRoute(g, "/:hospital/staff/:id/leave-requests/:request/history", authz.Public, h.leaveRequestHistory)
	g.POSTScopedHospital("/:hospital/staff/:id/leave-requests/:request/decision", PermLeaveApprove, "hospital", h.decideLeaveRequest)
	g.POSTHandlerScoped("/:hospital/staff/:id/leave-requests/:request/department-decision", PermLeaveApprove, "hospital", h.decideDepartmentLeaveRequest)
	g.POST("/:hospital/staff/:id/leave-requests/:request/cancellation", PermLeaveRequest, h.cancelLeaveRequest)
	g.POST("/:hospital/staff/:id/leave-requests/:request/revocation", PermLeaveApprove, h.revokeLeaveRequest)
	platform.ListRoute(g, "/:hospital/hr/leave-reports/monthly", authz.Public, h.leaveMonthlyReport)
	platform.ListRoute(g, "/:hospital/hr/leave-reports/status", authz.Public, h.leaveStatusReport)
	platform.ListRoute(g, "/:hospital/hr/duty-exchanges", authz.Public, h.listDutyExchanges)
	g.PUT("/:hospital/hr/duty-exchanges/:exchange", PermDutyRequest, h.putDutyExchange)
	g.GET("/:hospital/hr/duty-exchanges/:exchange", authz.Public, h.getDutyExchange)
	platform.ListRoute(g, "/:hospital/hr/duty-exchanges/:exchange/history", authz.Public, h.dutyExchangeHistory)
	g.POST("/:hospital/hr/duty-exchanges/:exchange/decision", PermDutyApprove, h.decideDutyExchange)
	g.POST("/:hospital/hr/duty-exchanges/:exchange/cancellation", PermDutyRequest, h.cancelDutyExchange)
	g.POST("/:hospital/hr/duty-exchanges/:exchange/revocation", PermDutyApprove, h.revokeDutyExchange)
	g.GET("/:hospital/hr/overtime-settings", authz.Public, h.getOvertimeSettings)
	g.PUT("/:hospital/hr/overtime-settings", PermOvertimeConfigure, h.putOvertimeSettings)
	platform.ListRoute(g, "/:hospital/hr/overtime-settings/history", authz.Public, h.overtimeSettingsHistory)
	platform.ListRoute(g, "/:hospital/hr/overtime-summary", authz.Public, h.overtimeSummary)
	platform.ListRoute(g, "/:hospital/hr/overtime", authz.Public, h.listOvertime)
	g.PUT("/:hospital/hr/overtime/:request", PermOvertimeRequest, h.putOvertime)
	g.GET("/:hospital/hr/overtime/:request", authz.Public, h.getOvertime)
	platform.ListRoute(g, "/:hospital/hr/overtime/:request/history", authz.Public, h.overtimeHistory)
	g.POST("/:hospital/hr/overtime/:request/decision", PermOvertimeApprove, h.decideOvertime)
	g.POST("/:hospital/hr/overtime/:request/cancellation", PermOvertimeRequest, h.cancelOvertime)
	g.POST("/:hospital/hr/overtime/:request/revocation", PermOvertimeApprove, h.revokeOvertime)
	g.GET("/:hospital/hr/attendance-settings", authz.Public, h.getAttendanceSettings)
	g.PUT("/:hospital/hr/attendance-settings", PermAttendanceConfigure, h.putAttendanceSettings)
	platform.ListRoute(g, "/:hospital/hr/attendance-settings/history", authz.Public, h.attendanceSettingsHistory)
	platform.ListRoute(g, "/:hospital/hr/attendance/punches", authz.Public, h.listPunches)
	g.PUT("/:hospital/hr/attendance/punches/:punch", PermAttendanceRecord, h.putPunch)
	g.GET("/:hospital/hr/attendance/punches/:punch", authz.Public, h.getPunch)
	g.POST("/:hospital/hr/attendance/punches/:punch/void", PermAttendanceRecord, h.voidPunch)
	platform.ListRoute(g, "/:hospital/hr/attendance", authz.Public, h.listAttendance)
	g.GET("/:hospital/hr/attendance-totals", authz.Public, h.attendanceTotals)
	g.GET("/:hospital/staff/:id/attendance", authz.Public, h.staffAttendance)
	platform.ListRoute(g, "/:hospital/hr/attendance/corrections", authz.Public, h.listCorrections)
	g.PUT("/:hospital/hr/attendance/corrections/:correction", PermAttendanceCorrect, h.putCorrection)
	g.GET("/:hospital/hr/attendance/corrections/:correction", authz.Public, h.getCorrection)
	platform.ListRoute(g, "/:hospital/hr/attendance/corrections/:correction/history", authz.Public, h.correctionHistory)
	platform.ListRoute(g, "/:hospital/hr/payroll/salary-heads", PermPayrollView, h.listSalaryHeads)
	g.PUT("/:hospital/hr/payroll/salary-heads/:id", PermPayrollConfigure, h.putSalaryHead)
	platform.ListRoute(g, "/:hospital/hr/payroll/salary-heads/:id/history", PermPayrollView, h.salaryHeadHistory)
	platform.ListRoute(g, "/:hospital/hr/payroll/salary-structures", PermPayrollView, h.listSalaryStructures)
	g.PUT("/:hospital/hr/payroll/salary-structures/:id", PermPayrollConfigure, h.putSalaryStructure)
	platform.ListRoute(g, "/:hospital/hr/payroll/salary-structures/:id/history", PermPayrollView, h.salaryStructureHistory)
	g.POST("/:hospital/hr/payroll/salary-structures/:id/preview", PermPayrollView, h.previewSalaryStructure)
	platform.ListRoute(g, "/:hospital/hr/payroll/statutory-rules", PermPayrollView, h.listStatutoryRules)
	g.PUT("/:hospital/hr/payroll/statutory-rules/:id", PermPayrollConfigure, h.putStatutoryRule)
	g.POST("/:hospital/hr/payroll/statutory-rules/:id/decision", PermPayrollApprove, h.decideStatutoryRule)
	g.POST("/:hospital/hr/payroll/statutory-rules/:id/withdraw", PermPayrollConfigure, h.withdrawStatutoryRule)
	platform.ListRoute(g, "/:hospital/hr/payroll/statutory-rules/:id/history", PermPayrollView, h.statutoryRuleHistory)
	g.POST("/:hospital/hr/payroll/statutory-preview", PermPayrollView, h.previewStatutory)
	g.POST("/:hospital/hr/payroll/income-tax-preview", PermPayrollView, h.previewIncomeTax)
	platform.ListRoute(g, "/:hospital/hr/payroll/salary-assignments", PermPayrollView, h.listSalaryAssignments)
	g.GET("/:hospital/hr/payroll/staff/:staff/salary-assignment", PermPayrollView, h.getSalaryAssignment)
	g.PUT("/:hospital/hr/payroll/staff/:staff/salary-assignment", PermPayrollConfigure, h.putSalaryAssignment)
	g.POST("/:hospital/hr/payroll/staff/:staff/salary-assignment/decision", PermPayrollApprove, h.decideSalaryAssignment)
	g.POST("/:hospital/hr/payroll/staff/:staff/salary-assignment/withdraw", PermPayrollConfigure, h.withdrawSalaryAssignment)
	g.GET("/:hospital/hr/payroll/staff/:staff/identifiers", PermPayrollView, h.getStaffIdentifiers)
	g.PUT("/:hospital/hr/payroll/staff/:staff/identifiers", PermPayrollConfigure, h.putStaffIdentifiers)
	g.POST("/:hospital/hr/payroll/staff/:staff/identifiers/decision", PermPayrollApprove, h.decideStaffIdentifiers)
	g.POST("/:hospital/hr/payroll/staff/:staff/identifiers/withdraw", PermPayrollConfigure, h.withdrawStaffIdentifiers)
	platform.ListRoute(g, "/:hospital/hr/payroll/staff/:staff/identifiers/history", PermPayrollView, h.staffIdentifierHistory)
	g.POST("/:hospital/hr/payroll/staff/:staff/identifiers/reveal", PermPayrollIdentifiersReveal, h.revealStaffIdentifier)
	platform.ListRoute(g, "/:hospital/hr/payroll/staff/:staff/salary-assignment/history", PermPayrollView, h.salaryAssignmentHistory)
	g.POST("/:hospital/hr/payroll/staff/:staff/salary-preview", PermPayrollView, h.previewStaffSalary)
	platform.ListRoute(g, "/:hospital/hr/payroll/staff/:staff/tax-regimes", PermPayrollView, h.listTaxRegimes)
	g.PUT("/:hospital/hr/payroll/staff/:staff/tax-regimes/:year", PermPayrollConfigure, h.putTaxRegime)
	platform.ListRoute(g, "/:hospital/hr/payroll/staff/:staff/tax-regimes/:year/history", PermPayrollView, h.taxRegimeHistory)
	g.GET("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year", PermPayrollView, h.getTaxDeclaration)
	g.PUT("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year", PermPayrollConfigure, h.putTaxDeclaration)
	g.POST("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/decision", PermPayrollApprove, h.decideTaxDeclaration)
	g.POST("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/withdraw", PermPayrollConfigure, h.withdrawTaxDeclaration)
	platform.ListRoute(g, "/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/history", PermPayrollView, h.taxDeclarationHistory)
	g.POST("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/reveal", PermPayrollIdentifiersReveal, h.revealTaxDeclarationParty)
	g.GET("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/evidence", PermPayrollView, h.listTaxEvidence)
	g.PUT("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/evidence/:file", PermPayrollConfigure, h.putTaxEvidence)
	g.PUT("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/evidence/:file/content", PermPayrollConfigure, h.uploadTaxEvidence)
	g.PUT("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/evidence/:file/retries/:attempt", PermPayrollConfigure, h.retryTaxEvidence)
	g.GET("/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/evidence/:file/content", PermPayrollView, h.downloadTaxEvidence)
	g.POST("/:hospital/hr/attendance/corrections/:correction/decision", PermAttendanceApprove, h.decideCorrection)
	g.POST("/:hospital/hr/attendance/corrections/:correction/cancellation", PermAttendanceCorrect, h.cancelCorrection)
	platform.ListRoute(g, "/:hospital/hr/attendance/periods", authz.Public, h.listPeriods)
	g.PUT("/:hospital/hr/attendance/periods/:period", PermAttendanceFinalise, h.putPeriod)
	g.GET("/:hospital/hr/attendance/periods/:period", authz.Public, h.getPeriod)
	g.POST("/:hospital/hr/attendance/periods/:period/finalisation", PermAttendanceFinalise, h.finalisePeriod)
	g.POST("/:hospital/hr/attendance/periods/:period/reopening", PermAttendanceFinalise, h.reopenPeriod)
	platform.ListRoute(g, "/:hospital/hr/attendance/periods/:period/history", authz.Public, h.periodHistory)
	platform.ListRoute(g, "/:hospital/hr/attendance/periods/:period/timesheets", authz.Public, h.listTimesheets)
	platform.ListRoute(g, "/:hospital/hr/attendance/periods/:period/timesheets/:timesheet/people", authz.Public, h.listTimesheetPeople)
	platform.ListRoute(g, "/:hospital/hr/attendance/periods/:period/timesheets/:timesheet/days", authz.Public, h.listTimesheetDays)
	platform.ListRoute(g, "/:hospital/hr/attendance/punch-report", authz.Public, h.punchReport)
	g.PUT("/:hospital/hr/shifts/:id", PermRosterManage, h.putShift)
	platform.ListRoute(g, "/:hospital/hr/shifts", authz.Public, h.listShifts)
	platform.ListRoute(g, "/:hospital/hr/shifts/:id/history", authz.Public, h.shiftHistory)
	g.GET("/:hospital/hr/roster-settings", authz.Public, h.getRosterSettings)
	g.PUT("/:hospital/hr/roster-settings", PermRosterManage, h.putRosterSettings)
	platform.ListRoute(g, "/:hospital/hr/roster-settings/history", authz.Public, h.rosterSettingsHistory)
	platform.ListRoute(g, "/:hospital/hr/roster-assignments", authz.Public, h.listStaffRosterAssignments)
	g.PUT("/:hospital/staff/:id/roster-assignment", PermRosterManage, h.putStaffRosterAssignment)
	platform.ListRoute(g, "/:hospital/staff/:id/roster-assignment/history", authz.Public, h.staffRosterAssignmentHistory)
	platform.ListRoute(g, "/:hospital/hr/rosters", authz.Public, h.listRosters)
	g.PUT("/:hospital/hr/rosters/:id", PermRosterManage, h.putRoster)
	g.GET("/:hospital/hr/rosters/:id", authz.Public, h.getRoster)
	platform.ListRoute(g, "/:hospital/hr/rosters/:id/allocations", authz.Public, h.rosterAllocations)
	platform.ListRoute(g, "/:hospital/hr/rosters/:id/revisions", authz.Public, h.rosterRevisions)
	g.POST("/:hospital/hr/rosters/:id/changes", PermRosterManage, h.changeRoster)
	g.POST("/:hospital/hr/rosters/:id/populate", PermRosterManage, h.populateRoster)
	g.POST("/:hospital/hr/rosters/:id/freeze", PermRosterManage, h.transitionRoster(rosterTransition{from: "draft", to: "frozen", checkClashes: true}, "frozen"))
	platform.ListRoute(g, "/:hospital/hr/rosters/:id/credential-clashes", PermRosterManage, h.rosterCredentialClashes)
	g.POST("/:hospital/hr/rosters/:id/discard", PermRosterManage, h.transitionRoster(rosterTransition{from: "draft", to: "discarded", needsReason: true, clearsRoster: true}, "discarded"))
	g.POST("/:hospital/hr/rosters/:id/unfreeze", PermRosterCorrect, h.transitionRoster(rosterTransition{from: "frozen", to: "draft", needsReason: true}, "unfrozen"))
	g.PUT("/:hospital/hr/masters/:id", PermMasterManage, h.putMaster)
	g.PUT("/:hospital/hr/masters/:id/department-links/:request", PermMasterManage, h.putDepartmentLink)
	g.GET("/:hospital/hr/masters/:id/department-links/:request", PermMasterManage, h.getDepartmentLink)
	platform.ListRoute(g, "/:hospital/hr/masters/:id/department-links", PermMasterManage, h.listDepartmentLinks)
	platform.ListRoute(g, "/:hospital/hr/masters", authz.Public, h.listMasters)
	platform.ListRoute(g, "/:hospital/hr/masters/:id/history", authz.Public, h.masterHistory)
	platform.ListRoute(g, "/:hospital/staff", authz.Public, h.listStaff)
}
