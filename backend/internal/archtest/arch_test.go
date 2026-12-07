// Package archtest enforces the architecture rules that lint alone
// cannot express precisely (same-module imports allowed, cross-module
// denied) and the registry-level invariants (unique migration IDs,
// subject/consumer naming).
package archtest

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/client"
	"golang.org/x/tools/go/packages"

	"github.com/tesserix/helivanta/internal/bootstrap"
	"github.com/tesserix/helivanta/internal/modules/billing"
	"github.com/tesserix/helivanta/internal/modules/drugmaster"
	"github.com/tesserix/helivanta/internal/modules/emergency"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/iam/loginclient"
	"github.com/tesserix/helivanta/internal/modules/lab"
	"github.com/tesserix/helivanta/internal/modules/mediconnect"
	"github.com/tesserix/helivanta/internal/modules/medicore"
	"github.com/tesserix/helivanta/internal/modules/organization"
	"github.com/tesserix/helivanta/internal/modules/patientmaster"
	"github.com/tesserix/helivanta/internal/modules/payments"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/internal/modules/practitioner"
	"github.com/tesserix/helivanta/internal/modules/privacy"
	"github.com/tesserix/helivanta/internal/modules/reference"
	"github.com/tesserix/helivanta/internal/modules/supply"
	"github.com/tesserix/helivanta/internal/modules/workforce"
	workforcecontract "github.com/tesserix/helivanta/internal/modules/workforce/contract"
	"github.com/tesserix/helivanta/internal/modules/workspace"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const modulesPrefix = "github.com/tesserix/helivanta/internal/modules/"

// allModules must list every registered module. bootstrap.Modules()
// (backend/internal/bootstrap/modules.go) — shared by cmd/api and
// cmd/migrate — is the runtime source of truth; keep them in sync (the
// generator prints a reminder, and TestMainRegistersExactlyAllModules
// below fails CI on drift).
func allModules() []platform.Module {
	return []platform.Module{iam.New(nil), reference.New(), drugmaster.New(), practitioner.New(), emergency.New(), medicore.New(), mediconnect.New(), privacy.New(), pharmacy.New(), payments.New(), billing.New(), supply.New(), lab.New(), patientmaster.New(), workforce.New(), workspace.New(), organization.New()}
}

// moduleOf maps a package path to its owning module name. Under
// packages.Config{Tests: true}, a module's own external test package and
// synthetic test-binary package get distinct PkgPaths built from the
// module's directory name: "<module>_test" (the external "_test" package)
// and "<module>.test" (the generated test-main package). Both belong to
// the same module as far as the cross-module-import rule is concerned, so
// strip those suffixes before comparing.
func moduleOf(pkgPath string) string {
	rest := strings.TrimPrefix(pkgPath, modulesPrefix)
	if rest == pkgPath {
		return ""
	}
	name := strings.SplitN(rest, "/", 2)[0]
	name = strings.TrimSuffix(name, ".test")
	name = strings.TrimSuffix(name, "_test")
	return name
}

// isContractImport reports whether imp is a module's published contract
// package — the one cross-module import permitted.
//
// Suffix match on "/contract" rather than an allowlist of paths: the
// point is the *shape* of the exception, not which modules currently use
// it, and a new module's contract should be legal to import the day it
// exists. What keeps this from being a hole is contract_test.go, which
// enforces that anything living behind this name is data only.
func isContractImport(imp string) bool {
	return strings.HasSuffix(imp, "/contract")
}

func TestModulesDoNotImportEachOther(t *testing.T) {
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedImports, Tests: true}, modulesPrefix+"...")
	if err != nil {
		t.Fatalf("load packages: %v", err)
	}
	for _, p := range pkgs {
		from := moduleOf(p.PkgPath)
		for imp := range p.Imports {
			to := moduleOf(imp)
			if to == "" || to == from {
				continue
			}
			if isContractImport(imp) {
				continue
			}
			t.Errorf("module %q imports module %q (%s -> %s): cross-module data flows only via events, except a module's /contract package", from, to, p.PkgPath, imp)
		}
	}
}

func TestMigrationIDsAreGloballyUnique(t *testing.T) {
	seen := map[string]string{}
	record := func(owner, id string) {
		if prev, dup := seen[id]; dup {
			t.Errorf("migration id %q used by both %s and %s", id, prev, owner)
		}
		seen[id] = owner
	}
	for _, m := range tenantdb.Migrations() {
		record("tenantdb", m.ID)
	}
	for _, m := range events.Migrations() {
		record("events", m.ID)
	}
	for _, mod := range allModules() {
		for _, m := range mod.Migrations() {
			record(mod.Name(), m.ID)
		}
	}
}

var (
	subjectRe  = regexp.MustCompile(`^helivanta\.[a-z]+\.[a-z]+\.[a-z_]+\.v\d+$`)
	consumerRe = regexp.MustCompile(`^[a-z]+-[a-z-]+$`)
)

func TestConsumerContracts(t *testing.T) {
	deps := platform.Deps{} // consumers are declared statically; nil deps fine for inspection
	for _, mod := range allModules() {
		for _, c := range mod.Consumers(deps) {
			if !consumerRe.MatchString(c.Name) {
				t.Errorf("module %s consumer name %q must match %s", mod.Name(), c.Name, consumerRe)
			}
			if !subjectRe.MatchString(c.Subject) {
				t.Errorf("module %s consumer subject %q must match %s", mod.Name(), c.Subject, subjectRe)
			}
		}
	}
}

// workflowsStub stands in for a Temporal client so modules build the consumer
// list they register in production; constructors only capture it.
type workflowsStub struct{ client.Client }

// everyFlagOn returns deps with Temporal wired and every boolean feature flag
// set, so modules whose consumers sit behind a flag list them; a flag added
// to platform.Deps later is covered without editing this.
func everyFlagOn() platform.Deps {
	deps := platform.Deps{Workflows: workflowsStub{}}
	v := reflect.ValueOf(&deps).Elem()
	for i := range v.NumField() {
		if f := v.Field(i); f.Kind() == reflect.Bool {
			f.SetBool(true)
		}
	}
	return deps
}

// oneConfirmingConsumer fails unless pharmacy-hospital-names is the only
// consumer of workforce's hospital_named.v1, whether or not Temporal and the
// feature flags are on. Workforce keeps one confirmation per announced
// version (#1653).
func oneConfirmingConsumer(mods []platform.Module) error {
	seen := map[string]bool{}
	for _, mod := range mods {
		for _, deps := range []platform.Deps{{}, {Workflows: workflowsStub{}}, everyFlagOn()} {
			for _, c := range mod.Consumers(deps) {
				if c.Subject == workforcecontract.SubjectHospitalNamed {
					seen[c.Name] = true
				}
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) != 1 || names[0] != "pharmacy-hospital-names" {
		return fmt.Errorf("consumers of %s are %v; %s", workforcecontract.SubjectHospitalNamed, names, secondConfirmerMsg)
	}
	return nil
}

const secondConfirmerMsg = "a second consumer needs per-consumer confirmation (#1653): workforce's next_attempt_at records one"

func TestHospitalNamedHasOneConfirmingConsumer(t *testing.T) {
	require.NoError(t, oneConfirmingConsumer(allModules()))
}

// stubConsumerModule proves the guard can fail without a production edit.
type stubConsumerModule struct {
	platform.Module
	consumers []events.Consumer
}

func (m stubConsumerModule) Consumers(platform.Deps) []events.Consumer { return m.consumers }

// workflowOnlyConsumerModule adds its consumer only when Temporal is wired, as workforce's own list differs.
type workflowOnlyConsumerModule struct{ platform.Module }

func (workflowOnlyConsumerModule) Consumers(deps platform.Deps) []events.Consumer {
	if deps.Workflows == nil {
		return nil
	}
	return []events.Consumer{{Name: "lab-hospital-names", Subject: workforcecontract.SubjectHospitalNamed}}
}

// flagGatedConsumerModule adds its consumer only behind a feature flag, as privacy and emergency do.
type flagGatedConsumerModule struct{ platform.Module }

func (flagGatedConsumerModule) Consumers(deps platform.Deps) []events.Consumer {
	if deps.Workflows == nil || !deps.EmergencyDispatchEnabled {
		return nil
	}
	return []events.Consumer{{Name: "lab-hospital-names", Subject: workforcecontract.SubjectHospitalNamed}}
}

func TestOneConfirmingConsumerRejectsAFlagGatedConsumer(t *testing.T) {
	err := oneConfirmingConsumer(append(allModules(), flagGatedConsumerModule{}))
	require.ErrorContains(t, err, secondConfirmerMsg)
	require.ErrorContains(t, err, "lab-hospital-names")
}

func TestOneConfirmingConsumerRejectsAWorkflowOnlyConsumer(t *testing.T) {
	err := oneConfirmingConsumer(append(allModules(), workflowOnlyConsumerModule{}))
	require.ErrorContains(t, err, secondConfirmerMsg)
	require.ErrorContains(t, err, "lab-hospital-names")
}

func TestOneConfirmingConsumerRejectsASecondConsumer(t *testing.T) {
	extra := stubConsumerModule{consumers: []events.Consumer{{Name: "lab-hospital-names", Subject: workforcecontract.SubjectHospitalNamed}}}
	err := oneConfirmingConsumer(append(allModules(), extra))
	require.ErrorContains(t, err, secondConfirmerMsg)
	require.ErrorContains(t, err, "lab-hospital-names")
}

// TestPublishedSubjectConstants derives its input from ⋃ Publishes()
// instead of a hand-maintained map. The map this replaced listed four
// subjects by hand and silently checked nothing when a fifth (iam's
// three) was never added to it — deriving from Publishes() means every
// module's declared subjects are covered automatically, including a
// module added after this test was written.
func TestPublishedSubjectConstants(t *testing.T) {
	for _, m := range allModules() {
		for _, s := range m.Publishes() {
			if !subjectRe.MatchString(s) {
				t.Errorf("module %q publishes %q, which must match %s", m.Name(), s, subjectRe)
			}
		}
	}
}

// TestMainRegistersExactlyAllModules guards registry parity: every module
// constructor in bootstrap.Modules() — the single shared constructor
// cmd/api and cmd/migrate both call — must also appear in allModules(),
// and vice versa. Without this, a module added to one but forgotten in
// the other silently skips either production registration or the
// arch/coverage checks that walk allModules().
//
// This used to source-parse cmd/api/main.go's `[]platform.Module{...}`
// literal directly. That broke the moment the module list moved into
// bootstrap.Modules() (Task 14) so cmd/api and cmd/migrate could share
// it instead of each hand-writing a copy — comparing against the shared
// constructor is both the fix and the simpler check.
func TestMainRegistersExactlyAllModules(t *testing.T) {
	registered := map[string]bool{}
	for _, m := range bootstrap.Modules(nil, nil) {
		registered[m.Name()] = true
	}
	if len(registered) == 0 {
		t.Fatalf("bootstrap.Modules() returned no modules")
	}

	expected := map[string]bool{}
	for _, mod := range allModules() {
		expected[mod.Name()] = true
	}

	for name := range registered {
		if !expected[name] {
			t.Errorf("bootstrap.Modules() registers module %q but allModules() in arch_test.go does not include it", name)
		}
	}
	for name := range expected {
		if !registered[name] {
			t.Errorf("allModules() in arch_test.go includes module %q but bootstrap.Modules() does not register it", name)
		}
	}
}

// TestModulesDoNotUseRawGinGroups keeps the compile-time guarantee that
// every route declares a permission: a module that reached for
// *gin.RouterGroup directly could register an unguarded route.
func TestModulesDoNotUseRawGinGroups(t *testing.T) {
	root := "../modules"
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(src), "gin.RouterGroup") {
			t.Errorf("%s references gin.RouterGroup; modules must use *platform.Router", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk modules: %v", err)
	}
}

// dryRouteRegistrationChecker is the MembershipChecker used everywhere
// arch tests register a module's routes only to inspect
// platform.Router.Declared() — no request is ever dispatched through
// these routers, so what IsMember answers is irrelevant. It exists
// purely because platform.NewRouter panics on a nil checker (#781): an
// arch test that built its router with a nil checker would itself be
// masking the exact defect that panic exists to catch.
type dryRouteRegistrationChecker struct{}

func (dryRouteRegistrationChecker) IsMember(context.Context, string, string) (bool, error) {
	return true, nil
}

// TestEveryDeclaredPermissionIsGranted catches a module that guards a
// route with a permission it never declared in Permissions() — the route
// would be permanently unreachable for every non-admin role.
func TestEveryDeclaredPermissionIsGranted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, m := range allModules() {
		// Public and NoTenantMembership both declare no permission — see
		// their doc comments in pkg/authz/authz.go.
		declaredByGrants := map[authz.Permission]bool{authz.Public: true, authz.NoTenantMembership: true}
		for _, g := range m.Permissions() {
			declaredByGrants[g.Permission] = true
		}
		e := gin.New()
		r := platform.NewRouter(e.Group("/v1"), dryRouteRegistrationChecker{}).WithCursorSealer(testutil.CursorSealer(t))
		m.Routes(r, platform.Deps{})
		for _, dr := range r.Declared() {
			if !declaredByGrants[dr.Permission] {
				t.Errorf("module %q guards a route with %q but does not declare it in Permissions()", m.Name(), dr.Permission)
			}
		}
	}
}

// routesDeclaring walks every registered module's routes (registration
// only — no request dispatched, see dryRouteRegistrationChecker) and
// returns "METHOD /path/without/the/v1/prefix" for every route declaring
// perm. The /v1 prefix is stripped by building the router directly at
// the root rather than under a /v1 group, so the strings this returns
// match noTenantMembershipAllowlist's keys exactly.
func routesDeclaring(t *testing.T, perm authz.Permission) []string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	var found []string
	for _, m := range allModules() {
		e := gin.New()
		r := platform.NewRouter(e.Group(""), dryRouteRegistrationChecker{}).WithCursorSealer(testutil.CursorSealer(t))
		m.Routes(r, platform.Deps{})
		for _, dr := range r.Declared() {
			if dr.Permission == perm {
				found = append(found, dr.Method+" "+dr.Path)
			}
		}
	}
	return found
}

// allDeclaredRoutes walks every registered module's routes (registration
// only — no request dispatched, see dryRouteRegistrationChecker) and
// returns every platform.DeclaredRoute with its path stripped of the /v1
// prefix, matching unpaginatedGETAllowlist's keys exactly. It shares the
// same registration walk as routesDeclaring rather than duplicating it;
// routesDeclaring filters to one permission, this returns everything so
// callers can filter on other fields (here, Method and Paginated).
func allDeclaredRoutes(t *testing.T) []platform.DeclaredRoute {
	t.Helper()
	gin.SetMode(gin.TestMode)
	var found []platform.DeclaredRoute
	for _, m := range allModules() {
		e := gin.New()
		r := platform.NewRouter(e.Group(""), dryRouteRegistrationChecker{}).WithCursorSealer(testutil.CursorSealer(t))
		m.Routes(r, platform.Deps{})
		found = append(found, r.Declared()...)
	}
	return found
}

// noTenantMembershipAllowlist is every route permitted to skip the
// tenant-membership check. Adding an entry is a security decision: such
// a route serves a caller who is not a member of the tenant their token
// names, so it must gate itself.
var noTenantMembershipAllowlist = map[string]string{
	"GET /iam/me/permissions": "reports what the caller resolved to; reveals nothing they did not already hold",
	"GET /iam/me/tenants":     "answers 'where do I belong'; unusable if it required belonging",
	"GET /iam/me/profile": "names the caller and their roles in the session tenant; a revoked member " +
		"gets roles: [] rather than a refusal (#1428, iam/me.go profile)",
	"POST /iam/me/tenant":   "gates on membership itself before minting (iam/me.go switchTenant)",
	"POST /iam/me/sign-out": "a revoked member must still be able to end their own session (iam/signout.go signOut)",
	"POST /auth/session/activity": "extends idle_deadline for a caller who is genuinely still present; " +
		"has nothing to do with what they are a member of (#848 Task 4, iam/activity.go)",
	"POST /auth/renew": "runs its OWN ListRoles/hasBindingForTenant membership re-check, the exact " +
		"mechanism Login uses, so RequireMembership's differently-shaped IsMember check must not " +
		"run ahead of it (#916, iam/renew.go)",
}

// TestNoTenantMembershipAllowlist pins the set of routes permitted to
// skip RequireMembership to an explicit, reviewed list (#781). The
// safety of every other route depends on this set staying small, so
// growing it must be a deliberate edit here, not an incidental one at
// the call site.
func TestNoTenantMembershipAllowlist(t *testing.T) {
	found := routesDeclaring(t, authz.NoTenantMembership)
	var want []string
	for k := range noTenantMembershipAllowlist {
		want = append(want, k)
	}
	require.ElementsMatch(t, want, found,
		"a route skipping the membership check must be added to noTenantMembershipAllowlist with a reason")
}

// unpaginatedGETAllowlist is every GET route permitted to return a
// collection-shaped body without a cursor. Two kinds qualify:
//
//   - single-item reads, which return one object
//   - collections bounded by construction rather than by tenant data:
//     a fixed role set, a person's memberships, a resolved permission set
//
// Anything else is a collection that will truncate silently once a
// tenant has enough rows, which is #816. Adding an entry here is a
// decision a reviewer sees.
var unpaginatedGETAllowlist = map[string]string{
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/rows/:row/candidates": "ranked published-pack search for one private original-actor row, bounded to20 with explicit truncation and query refinement; no unbounded history",

	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/rows/:row/selections/latest":   "one nullable original-actor row proposal head; its history is separately cursor-paginated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/rows/:row/selections/:command": "one immutable original-actor command receipt for the exact preview row; its history is separately cursor-paginated",

	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/source/columns":                                            "one immutable source-version and worksheet projection with at most 64 header names/positions; no sample cells, source rows or history",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/latest":                                           "one nullable latest retained preview receipt from a bounded revision lookup; source rows remain separately cursor-paginated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/import-mappings/:profile/latest":                                          "one latest revision of an explicitly scoped mapping profile; bounded by its unique head",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/import-mappings/:profile/revisions/:command":                              "one immutable command receipt under a verified outlet and mapping profile; history is separately cursor-paginated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview":                                         "one immutable staged preview receipt with at most 64 column bindings; source rows are a separate paginated collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/validations/latest":                      "one nullable latest immutable preparation receipt for an original-actor preview, bounded by its unique version index; progress and rows remain separate",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/validations/:validation":                 "one immutable original-actor preparation receipt with scalar source fingerprints/counts; no rows or history are embedded",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/validations/:validation/chunks/:command": "one immutable command receipt bounded to100 rows and4MiB; row collection has separate cursor pagination",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/validations/:validation/progress":        "one scalar validation progress summary with exact persisted counts and source state; no row/history array",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch":                                                           "one immutable source intent with current progress and at most 16 worksheet names; no source rows or history are embedded",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/templates/:template/revisions/:command":                                   "One immutable template command receipt; discovery and revision history use cursor pagination.",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/templates/:template/revisions/:command/sources":                           "One exact template revision snapshot with at most 100 ordered requirements; not a source catalogue or history collection.",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/operating-readiness":                                                                "one scoped setup assessment: exactly three typed checks and at most three permission-filtered next steps; no embedded collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/barcodes/:gtin":                                                           "Exact outlet GTIN lookup returns one product, never a collection (#1688).",
	"GET /practitioners/:practitioner/registrations/:registration/source-reconciliations/:reconciliation/withdrawals/:withdrawal":           "one immutable source-reconciliation withdrawal receipt within the exact practitioner/registration/reconciliation path",
	"GET /practitioners/:practitioner/registrations/:registration/source-reconciliations/:reconciliation":                                   "one immutable registration source-reconciliation receipt, not reconciliation history",
	"GET /practitioners/:practitioner/registrations/:registration/revisions/:revision/verifications/:verification":                          "one immutable registration verification receipt for the exact revision and verification identity",
	"GET /practitioners/:practitioner/registrations/:registration/verification-revocations/:revocation":                                     "one immutable registration verification revocation receipt",
	"GET /practitioners/:practitioner/registrations/:registration/verification":                                                             "one current registration attestation projection; clinical authority remains not_evaluated",
	"GET /practitioners/registration-policies/:policy":                                                                                      "one tenant-local registration source policy, not the policy collection",
	"GET /practitioners/registration-policies/:policy/revisions/:revision":                                                                  "one immutable registration source-policy revision",
	"GET /practitioners/:practitioner/qualifications/:qualification/revisions/:revision/evidence/:file":                                     "one exact credential-revision evidence metadata record; evidence collections use ListRoute",
	"GET /practitioners/:practitioner/qualifications/:qualification/revisions/:revision/evidence/:file/content":                             "one reauthorized exact-generation private evidence file bounded by the attachment size limit; no JSON collection",
	"GET /practitioners/:practitioner/qualifications/:qualification/revisions/:revision/reviews/:review":                                    "one immutable review receipt for the exact registration or qualification revision",
	"GET /practitioners/specialties/:specialty/retirements/:retirement":                                                                     "one immutable specialty retirement receipt",
	"GET /practitioners/specialties/:specialty":                                                                                             "one tenant-local specialty record",
	"GET /practitioners/:practitioner/qualifications/:qualification":                                                                        "one qualification record under the exact practitioner",
	"GET /practitioners/:practitioner/qualifications/:qualification/revisions/:revision":                                                    "one immutable qualification revision under the exact practitioner and qualification",
	"GET /practitioners/steward-appointments/:appointment":                                                                                  "one manager-scoped steward appointment; appointment history uses ListRoute",
	"GET /practitioners/my/steward-appointments/:appointment":                                                                               "one caller-bound steward appointment; caller appointment history uses ListRoute",
	"GET /practitioners/my/steward-appointment":                                                                                             "one current accepted caller-bound steward appointment, not a list of nominees",
	"GET /practitioners/:practitioner/registrations/:registration/revisions/:revision/reviews/:review":                                      "one immutable review receipt for the exact registration or qualification revision",
	"GET /practitioners/:practitioner/registrations/:registration/revisions/:revision/evidence/:file/content":                               "one reauthorized exact-generation private evidence file bounded by the attachment size limit; no JSON collection",
	"GET /practitioners/:practitioner/registrations/:registration/revisions/:revision/evidence/:file":                                       "one exact credential-revision evidence metadata record; evidence collections use ListRoute",
	"GET /practitioners/:practitioner":                                                                                                       "one exact tenant-local practitioner record",
	"GET /practitioners/:practitioner/registrations/:registration":                                                                           "one registration record under the exact practitioner",
	"GET /practitioners/:practitioner/registrations/:registration/revisions/:revision":                                                       "one immutable registration revision under the exact practitioner and registration",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/verification-policy-drafts/:policy/revisions/:revision":                              "one immutable administrative policy draft revision; revision collections use ListRoute",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/prescriptions/:id/review-context":                                                    "one audited outlet-scoped prescription source context with at most 20 validated lines; no prescription collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/payables/:id/purchase-tax":                                                  "one current immutable tax evidence version for one posted bill, at most its 100 original lines",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/reorder-products/:id":                                                      "one current outlet-scoped product identity/version for reorder administration; no collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/low-products/overview":                                                         "one outlet-scoped aggregate count with observation metadata; no product collection",
	"GET /supply/hospitals/:hospital/partner-grants/:product/:grant/terms/:terms/shipment-source":                                            "one current grant-scoped source identity projection; shipment-order and shipment collections use ResourceListRoute",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/tally/ledger-maps/:map":                                                     "one immutable ledger-map version, at most 1,000 entries (ADR-0076)",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/tally/preview":                                                              "one period summary; its heads are bounded with the map at 1,000 and the read at 5,000 vouchers, else 413 (ADR-0076)",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/tally/vouchers.xml":                                                         "one file of at most 5,000 vouchers and 8 MiB, refused with 413 rather than cut off (ADR-0076)",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/allocations/:allocation":                           "one immutable allocation and optional unique reversal reference",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/allocations/:allocation/recovery":                  "one original actor-bound allocation receipt",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/allocations/:allocation/reversal":                  "zero or one immutable full allocation reversal",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/allocations/:allocation/reversals/:entry/recovery": "one original actor-bound allocation reversal receipt",

	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/matches/:match":                           "one immutable financial match with its optional unique reversal reference; no collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/matches/:match/recovery":                  "one original actor-bound immutable financial match receipt",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/matches/:match/reversal":                  "zero or one immutable full-match reversal; no collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/matches/:match/reversals/:entry/recovery": "one original actor-bound financial match reversal receipt",

	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-returns/:return":                                                                                        "one immutable return aggregate with at most 100 guarded lines; no return collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-returns/:return/note.html":                                                                              "one audited dispatched return document, at most 100 frozen lines and 1 MiB; no collection query",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-returns/preparation/:payable":                                                                           "one original bill with at most 100 immutable inventory receipts; no collection query",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-returns/:return/preparation":                                                                            "one original actor-bound preparation receipt; no command collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit":                                                                                        "one audited financial document and guarded current credit position; no collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/allocations/:allocation/context":                                                        "one original allocation with current owner credit, bill balances and versions",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/context":                                                                                "one current credit position with the owner outlet date and timezone",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/matches/:match/context":                                                                 "one original match with current owner credit and exact return attribution across credits",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/recovery":                                                                               "one immutable actor-bound credit creation receipt",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/void":                                                                                   "zero or one audited immutable financial void record",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-credits/:credit/voids/:entry/recovery":                                                                  "one immutable actor-bound financial void receipt",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-returns/:return/cancellations/:cancellation":                                                            "one actor-bound immutable cancellation receipt; no command collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/supplier-returns/:return/dispatches/:dispatch":                                                                   "one actor-bound immutable dispatch receipt; no command collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/holds/:hold":                                                                                                        "one actor-bound immutable physical-hold receipt; no collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/reorder-products/:id/consumption":                                                                               "one product/outlet-scoped aggregate observation over a maximum 90-day calendar window; no movement collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/products/:id/reorder-level":                                                                                     "one current product/outlet reorder-level receipt or explicit null; never a history collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/products/:id/reorder-levels/:command":                                                                           "one immutable product/outlet/command-scoped reorder-level receipt; never a collection",
	"GET /workforce/hospitals/:hospital/staff/:id/mfa-recoveries/:command":                                                                                                        "one tenant/employer/Staff/initiator-scoped recovery receipt containing only command ID and lifecycle state; never a collection",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/mfa-recoveries/:command":                                                                                                       "one tenant/employer/Staff/initiator-scoped recovery receipt containing only command ID and lifecycle state; never a collection",
	"GET /workforce/suppliers/:supplier/staff/:id/mfa-recoveries/:command":                                                                                                        "one tenant/employer/Staff/initiator-scoped recovery receipt containing only command ID and lifecycle state; never a collection",
	"GET /workforce/hospitals/:hospital/staff/:id/account-unlocks/:command":                                                                                                       "one initiator-scoped unlock receipt (#855), command ID and result only; never a collection",
	"GET /workforce/hospitals/:hospital/staff/:id/account-lock-state":                                                                                                             "one reviewed account's {locked, unlockable} flags (#855 D5); never a collection",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/account-unlocks/:command":                                                                                                      "one initiator-scoped unlock receipt (#855), command ID and result only; never a collection",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/account-lock-state":                                                                                                            "one reviewed account's {locked, unlockable} flags (#855 D5); never a collection",
	"GET /workforce/suppliers/:supplier/staff/:id/account-unlocks/:command":                                                                                                       "one initiator-scoped unlock receipt (#855), command ID and result only; never a collection",
	"GET /workforce/suppliers/:supplier/staff/:id/account-lock-state":                                                                                                             "one reviewed account's {locked, unlockable} flags (#855 D5); never a collection",
	"GET /workspace/release-capabilities":                                                                                                                                         "one account-bound snapshot with exactly the compiled capability key set; no unbounded records",
	"GET /iam/governance-grants/:id":                                                                                                                                              "one retained governance grant and its current stored head; no collection",
	"GET /iam/staff-account-commands/:id":                                                                                                                                         "one immutable identity-owner command receipt bound to its exact tenant and initiating owner; never a collection",
	"GET /pharmacy/pharmacies/:pharmacy/business-profile":                                                                                                                         "one scoped pharmacy business profile",
	"GET /workforce/hospitals/:hospital/business-profile":                                                                                                                         "one scoped hospital business profile",
	"GET /pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/supplier-shipments/:shipment/receipts/:receipt/creation-receipt":                                   "one exact original receipt, bound to its current original Staff actor; never a collection",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/receiving-response-access":                                          "one exact source receiving-response admission under current purpose-specific duty; never a collection",
	"GET /supply/hospitals/:hospital/departments/:department/pharmacies/:organization/outlets/:location/supplier-orders/:order/receiving-response-access":                         "one exact hospital pharmacy receiving-response admission under current department duty; never a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/supplier-shipments/:shipment/receipts/:receipt/releases/:release":                                  "one exact immutable receipt-bound physical release; never a collection",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/shipments/:shipment/receiving/responses/:response":                  "one immutable response under exact order/shipment and original actor/Staff binding; history collections are paginated",
	"GET /supply/hospitals/:hospital/departments/:department/pharmacies/:organization/outlets/:location/supplier-orders/:order/shipments/:shipment/receiving/responses/:response": "one immutable response under exact order/shipment and original actor/Staff binding; history collections are paginated",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/review-access":                                                      "one current purpose-specific source review admission for the exact retained order; not an assignment directory or review command",
	"GET /supply/hospitals/:hospital/departments/:department/pharmacies/:organization/outlets/:location/supplier-orders/:order/review-access":                                     "one current purpose-specific source review admission for the exact retained order; not an assignment directory or review command",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/shipments/:shipment/receiving":                                      "one current source-scoped receiving summary under the retained order and exact shipment",
	"GET /supply/hospitals/:hospital/departments/:department/pharmacies/:organization/outlets/:location/supplier-orders/:order/shipments/:shipment/receiving":                     "one current source-scoped receiving summary under the retained order and exact shipment",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order":                                                                    "one current source-scoped order or immutable actor-bound command receipt; collections use bounded cursor pagination",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/commands/:command":                                                  "one current source-scoped order or immutable actor-bound command receipt; collections use bounded cursor pagination",
	"GET /supply/hospitals/:hospital/departments/:department/pharmacies/:organization/outlets/:location/supplier-orders/:order":                                                   "one current source-scoped order or immutable actor-bound command receipt; collections use bounded cursor pagination",
	"GET /supply/hospitals/:hospital/departments/:department/pharmacies/:organization/outlets/:location/supplier-orders/:order/commands/:command":                                 "one current source-scoped order or immutable actor-bound command receipt; collections use bounded cursor pagination",
	"GET /pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/supplier-shipments/:shipment/receipts/:receipt/corrections/:correction":                            "one exact immutable correction receipt; never a collection",
	"GET /supply/parties/:party/operating-locations/:premise/supplier-orders/:order/allocations/:allocation":                                                                      "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /supply/parties/:party/operating-locations/:premise/supplier-orders/:order/allocations/:allocation/creation-receipt":                                                     "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /supply/parties/:party/operating-locations/:premise/supplier-orders/:order/allocations/:allocation/commands/:command":                                                    "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/supplier-orders/:order/allocations/:allocation":                                                                           "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/supplier-orders/:order/allocations/:allocation/creation-receipt":                                                          "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/supplier-orders/:order/allocations/:allocation/commands/:command":                                                         "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/pharmacies/:pharmacy/outlets/:outlet/supplier-orders/:order/allocations/:allocation":                               "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/pharmacies/:pharmacy/outlets/:outlet/supplier-orders/:order/allocations/:allocation/creation-receipt":              "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/pharmacies/:pharmacy/outlets/:outlet/supplier-orders/:order/allocations/:allocation/commands/:command":             "one exact allocation, creation receipt or actor-bound command; never a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/supplier-shipments/:shipment/receiving":                                                            "one exact shipment receiving summary or receipt; never a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/supplier-shipments/:shipment/receipts/:receipt":                                                    "one exact shipment receiving summary or receipt; never a collection",
	"GET /supply/supplier-orders/:order/shipments/:shipment/receiving":                                                                                                            "one exact shipment receiving summary or receipt; never a collection",
	"GET /supply/hospitals/:hospital/departments/:department/outlets/:outlet/purchase-orders/:order":                                                                              "one owner-scoped purchase order or immutable actor-bound command receipt; no collection or unbounded lookup",
	"GET /supply/hospitals/:hospital/departments/:department/outlets/:outlet/purchase-orders/:order/proposal-receipt":                                                             "one owner-scoped purchase order or immutable actor-bound command receipt; no collection or unbounded lookup",
	"GET /supply/hospitals/:hospital/departments/:department/outlets/:outlet/purchase-orders/:order/commands/:command":                                                            "one owner-scoped purchase order or immutable actor-bound command receipt; no collection or unbounded lookup",
	"GET /supply/supplier-orders/:order":                                                      "one owner-scoped purchase order or immutable actor-bound command receipt; no collection or unbounded lookup",
	"GET /supply/supplier-orders/:order/commands/:command":                                    "one owner-scoped purchase order or immutable actor-bound command receipt; no collection or unbounded lookup",
	"GET /iam/supplier-grants/:id":                                                            "one source-private supplier grant; collection uses ListRoute",
	"GET /iam/supplier-grants/:id/commands/:command":                                          "one actor-bound immutable grant decision receipt",
	"GET /iam/hospitals/:hospital/supplier-grants/:id":                                        "one hospital-scoped recipient grant projection",
	"GET /iam/hospitals/:hospital/supplier-grant-offers/:id":                                  "one hospital-private offer; collection uses ListRoute",
	"GET /iam/hospitals/:hospital/supplier-grant-offers/:id/commands/:command":                "one actor-bound hospital consent receipt",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/trading-scopes/:id":                   "one outlet trading scope; collection uses ListRoute",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/trading-scopes/:id/proposal-receipt":  "one immutable trading-scope proposal receipt",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/trading-scopes/:id/commands/:command": "one immutable trading-scope review receipt",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/licences/:id/revocations/:revocation": "one immutable licence revocation receipt",
	"GET /supply/relationships/:relationship":                                                 "one bilateral relationship; collection uses ListRoute",
	"GET /supply/relationships/:relationship/proposal-receipt":                                "one immutable bilateral relationship proposal",
	"GET /supply/relationships/:relationship/commands/:command":                               "one actor-bound bilateral decision receipt",

	"GET /iam/operating-duties/:id":                                                                               "one private typed operating duty lifecycle record",
	"GET /iam/operating-duties/:id/proposal-receipt":                                                              "one immutable actor-bound operating duty preparation receipt",
	"GET /iam/operating-duties/:id/commands/:command":                                                             "one immutable actor-bound operating duty decision receipt",
	"GET /iam/operating-governance-employers/:kind/:employer/duties/:id":                                          "one path-bound native duty lifecycle record, not a collection",
	"GET /iam/operating-governance-employers/:kind/:employer/duties/:id/proposal-receipt":                         "one original-maker/source-bound immutable native preparation receipt",
	"GET /iam/operating-governance-employers/:kind/:employer/duties/:id/commands/:command":                        "one original-actor/source-bound immutable native decision receipt",
	"GET /drugmaster/products/by-gtin/:gtin/stock-reference":                                                      "one current published stock reference for one exact GTIN",
	"GET /supply/parties/:party/operating-locations/:premise/stock/products/by-gtin/:gtin":                        "one current stock-purpose reference at the authorized source location",
	"GET /pharmacy/pharmacies/:pharmacy/operating-locations/:outlet/stock/batches/:id":                            "one immutable batch identity at the duty's exact outlet",
	"GET /pharmacy/pharmacies/:pharmacy/operating-locations/:outlet/stock/receipts/:id":                           "one immutable quarantined receipt at the duty's exact outlet",
	"GET /supply/parties/:party/operating-locations/:premise/stock/receipts/:receipt/quality-decisions/:decision": "immutable source-scoped stock quality receipt; current stock access is required",
	"GET /supply/parties/:party/operating-locations/:premise/stock/receipts/:receipt/inspection":                  "current authorized source-scoped identity and quality evidence; not trade availability",
	"GET /supply/parties/:party/operating-locations/:premise/stock/receipts/:receipt":                             "one immutable physical receipt at the authorized source location",
	"GET /supply/parties/:party/operating-locations/:premise/stock/receipts/:receipt/identity-checks/:check":      "one immutable product observation for one physical receipt",
	"GET /workforce/suppliers/:supplier":                                                                          "one owned supplier employer registration",
	"GET /workforce/suppliers/:supplier/staff/:id":                                                                "one private supplier Staff directory record",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/account-links/:link":                                           "one private reviewed account-link state",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/account-links/:link/proposal-receipt":                          "one immutable attributable account-link proposal receipt",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/account-links/:link/commands/:command":                         "one immutable actor-bound account-link decision receipt",
	"GET /workforce/suppliers/:supplier/staff/:id/account-links/:link":                                            "one private reviewed account-link state",
	"GET /workforce/suppliers/:supplier/staff/:id/account-links/:link/proposal-receipt":                           "one immutable attributable account-link proposal receipt",
	"GET /workforce/suppliers/:supplier/staff/:id/account-links/:link/commands/:command":                          "one immutable actor-bound account-link decision receipt",

	"GET /iam/partner-grant-drafts/:id": "one immutable owner-tenant proposal; collections use signed cursor pagination",

	"GET /iam/partner-groups/:id":                                                                   "one tenant-scoped partner group; directory and history are cursor-paginated",
	"GET /iam/partner-groups/:id/commands/:command":                                                 "one immutable exact partner-group command receipt",
	"GET /iam/hospitals/:hospital/partner-member-capabilities":                                      "one hospital-scoped response with two fixed capability booleans",
	"GET /iam/hospitals/:hospital/partner-groups/:group/member-proposals/:member":                   "one scoped membership proposal and source observation; directory and history are cursor-paginated",
	"GET /iam/hospitals/:hospital/partner-groups/:group/member-proposals/:member/commands/:command": "one immutable exact membership command receipt under current scoped read authority",

	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/hospitals/:hospital/staff-department-bindings/:binding":                        "one exact relationship and current source state; lists and history are separately paginated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/hospitals/:hospital/staff-department-bindings/:binding/commands/:command":      "one immutable relationship command receipt; history is separately paginated",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-proposals/:proposal/cutoffs/commands/:command":                       "one original-actor immutable cutoff receipt; cutoff history is separately paginated",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-proposals/:proposal/cutoffs/context":                                 "one exact-approved-revision context and at most one current cutoff; history is separately paginated",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-proposals/:proposal/context":                                         "one exact-version protected proposal/draft context with at most three 500-character reasons; no collection",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-review-source":                                                       "one scoped Staff reviewed-generation source; no collection",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-proposals/:proposal":                                                 "one explicitly addressed posting proposal; proposal lists/history remain paginated",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-proposals/:proposal/decisions/:command":                              "one immutable decision command receipt; no collection",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-proposals/:proposal/commands/:command":                               "one immutable submission command receipt; no collection",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-draft-source":                                                        "one scoped Staff concurrency basis; no collection",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-drafts/:posting":                                                     "one scoped posting draft; no collection",
	"GET /workforce/hospitals/:hospital/posting-staff/:id/posting-drafts/:posting/commands/:command":                                   "one scoped immutable command receipt; no collection",
	"GET /workforce/hospitals/:hospital/staff/:id/posting-draft-source":                                                                "one minimal Staff concurrency basis; no collection",
	"GET /workforce/hospitals/:hospital/staff/:id/posting-drafts/:posting":                                                             "one current preparation draft; draft lists and history remain cursor-paginated",
	"GET /workforce/hospitals/:hospital/staff/:id/posting-drafts/:posting/commands/:command":                                           "one retained command receipt; no collection",
	"GET /workforce/hospitals/:hospital/hr/masters/:id/department-links/:request":                                                      "one retained HR-to-structure mapping receipt by exact tenant/hospital/master/request; history is a separate paginated collection",
	"GET /organization/hospitals/:hospital/departments/:node/revisions/:revision":                                                      "one retained structural revision by tenant/hospital/node/revision; history uses a separate bounded list (ADR-0051)",
	"GET /organization/hospitals/:hospital/registrations/:request":                                                                     "one immutable registration request selected by tenant, hospital and UUID; no collection (ADR-0051)",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-reviews/:review/activation-source":                                        "one minimized eligibility receipt for one exact approved employment review, with no collection or evidence payload",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-reviews/:review/evidence/:file/content":                                   "one frozen review-selected file capped at 10 MiB, with generation and authority rechecked before release",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-reviews/:review":                                                          "one private immutable pending submission and current state; its exact evidence child set is constrained to one through twenty at commit and cannot be extended later",
	"GET /workforce/hospitals/:hospital/staff/:id/person-reviews/:review":                                                              "one private person-review receipt and current effectiveness; its frozen evidence is bounded to ten files and history is cursor-paginated",
	"GET /workforce/hospitals/:hospital/staff/:id/person-reviews/:review/evidence/:file/content":                                       "one review-bound, generation-pinned image capped at 10 MiB; current original authority is rechecked after storage I/O",
	"GET /iam/membership-enrollments/:id":                                                                                              "one tenant-scoped immutable enrollment receipt by its command primary key; history uses ListRoute",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-periods/:period/revisions/:version/evidence/:binding":                     "one private evidence binding; evidence list and history are cursor-paginated",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-periods/:period/revisions/:version/evidence/:binding/content":             "one reauthorized protected file at its pinned scanned generation",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-preparation-periods/:period/revisions/:version/evidence/:binding":         "one exact current-source authorized employment evidence binding; collections and history remain sealed and bounded",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-preparation-periods/:period/revisions/:version/evidence/:binding/content": "one current-source authorized protected file at the exact canonical binding generation",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-preparation-documents/:file":                                              "one exact selected Staff employment file metadata/status under current native source and basis; never a collection",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-preparation-documents/:file/content":                                      "one current-source-authorized selected employment file, scanner/generation bound and capped at 10 MiB; never a collection",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-preparation-source":                                                       "one current governance-authorized concurrency basis for the selected Staff record; no collection",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-preparation-periods/:period":                                              "one governance-authorized employment draft selected by its real period ID; draft lists and revision history remain cursor-paginated",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-source":                                                                   "one minimal employment source for one authorized Staff record",
	"GET /workforce/hospitals/:hospital/staff/:id/employment-periods/:period":                                                          "one private employment draft; period list and revision history are cursor-paginated",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/employment-source":                                                                  "one minimal employment source for one pharmacy Staff record",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/employment-periods/:period":                                                         "one private pharmacy employment draft; period list and revision history are cursor-paginated",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/employment-periods/:period/revisions/:version/evidence/:binding":                    "one private pharmacy evidence binding; evidence list and history are cursor-paginated",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/employment-periods/:period/revisions/:version/evidence/:binding/content":            "one reauthorized protected pharmacy file at its pinned scanned generation",
	"GET /workforce/hospitals/:hospital/identity-staff/:id/checks/:check":                                                              "one hospital/staff-scoped identity case; case list and revision history are cursor-paginated",
	"GET /iam/hospitals/:hospital/assignment-proposals/:id/account":                                                                    "one current account presentation for the selected proposal; not a user or Staff collection",
	"GET /iam/hospitals/:hospital/assignment-templates":                                                                                "finite canonical versioned assignment definitions, with current hospital governance admission; no tenant record collection",
	"GET /iam/staff-access-templates":                                                            "finite canonical catalogue of three versioned templates, no tenant record collection",
	"GET /workforce/hospitals/:hospital/identity-staff/:id":                                      "one current identity review source for an authorized staff UUID",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/products/:id/schedule":         "one product's class in force with its last 50 declarations",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/products/:id/price-control":    "one product's NPPA price control in force with its last 50 declarations",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/service-charges":                         "an outlet's service charges, which the schema holds to 50",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/service-charges/:charge":                 "one service charge with its last 50 versions",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/credit-notes/:id":                        "one credit note: its lines, at most the 200 batch lines of one sale; the list is paginated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/counter-payments/:id":                    "one payment request by id, not a collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/counter-payments/:id/refund":             "one immutable full unused-payment refund receipt per request; database primary key, not a collection",
	"GET /payments/razorpay-account":                                                             "the tenant's one provider account, not a collection",
	"GET /patients/pharmacy-lookup":                                                              "one patient by exact MRN, or 404; never a collection",
	"GET /medicore/hospitals/:hospital/beds/:bed/occupant":                                       "one bed's current occupant, or 404; never a collection",
	"GET /medicore/hospitals/:hospital/rooms/:room/occupant":                                     "one room's single occupant, or 404/409 ambiguous; never a collection",
	"GET /medicore/hospitals/:hospital/admissions/:admission":                                    "one admission with its bounded occupancy history",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/reports/daily":                           "one row per outlet day and currency with activity, in a period of at most 366 days",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/registers/h1/export":                     "an audited CSV bounded to 1000 entries and 366 days; larger periods are refused, never truncated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/registers/prescriptions/export":          "a bounded CSV download (1,000 entries) of one period, refused rather than truncated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/discount-ceiling":                        "the one discount ceiling in force at an outlet",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/invoice-profile":                         "the one invoice profile in force at an outlet",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/sales/availability":                      "one product's sellable units and nearest expiry",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/sales/:id":                               "one invoice: at most 200 batch lines and 5 tenders; the sales list is paginated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/ward-indents/:id":                        "one indent with at most 50 requested lines, not a collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/sales/:id/summary":                       "one sale's statement: its at most 200 lines and 5 charges, tenders by kind, and at most 100 credit notes listed (totals count every note; the credit-notes list is paginated)",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/opd-encounters":                          "a counter lookup bounded to one registered patient's 20 newest citable OPD visits at one hospital",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/products/:id/category":         "one product's category in force and its 50 newest category declarations",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/prescriptions/open-lines":                "a counter lookup bounded to the 50 newest dispensable lines of one product",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/prescriptions/:id":                       "one prescription record; the prescriptions list is paginated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/prescriptions/:id/images/:file/download": "the bytes of one released page, not a collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/licences/:id/evidence/:file/download":    "one generation-bound released licence image, bounded to 10 MiB and audited",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/licence-status":                          "one outlet's licence state for today; licences themselves use cursor pagination",
	"GET /medicore/hospitals/:hospital/patients/:patient/allergies":                              "one patient's allergy status and active entries; audited read",
	"GET /medicore/hospitals/:hospital/patients/:patient/allergies/:id/history":                  "one allergy entry's versions; ended by its first correction",
	"GET /medicore/hospitals/:hospital/patients/:patient/weights/latest":                         "one weight observation",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/reports/prescribers":                     "the period's distinct prescribers, at most 200 with a more flag; a picker, not a register",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/reports/items.csv":                       "a report's CSV, at most 5000 rows and 8 MiB; larger is refused, never cut off",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/reports/receipts.csv":                    "a report's CSV, at most 5000 rows and 8 MiB; larger is refused, never cut off",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/reports/stock-sales.csv":                 "a report's CSV, at most 5000 rows and 8 MiB; larger is refused, never cut off",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/reports/patient-sales.csv":               "a report's CSV, at most 5000 rows and 8 MiB; larger is refused, never cut off",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/reports/daily.csv":                       "a report's CSV, at most 5000 rows and 8 MiB; larger is refused, never cut off",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/sales/worklist.csv":                      "a report's CSV, at most 5000 rows and 8 MiB; larger is refused, never cut off",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/drugmaster":                    "current published medicine pick list capped at 20; exact outlet access required",
	"GET /drugmaster/search":                                                       "typeahead pick list capped at 20 best matches of shared reference data; no tenant or patient rows",
	"GET /drugmaster/formulations/:id":                                             "one formulation version in force on one date",
	"GET /drugmaster/products/:id":                                                 "one product version in force today",
	"GET /drugmaster/products/by-gtin/:gtin":                                       "one product resolved by barcode",
	"GET /iam/hospitals/:hospital/assignment-proposals/:id":                        "one canonical proposal selected by ID under current hospital governance authority; list/history/decisions use bounded resource cursors",
	"GET /iam/assignment-proposals/:id":                                            "one tenant-scoped proposal by stable ID; lists and history are separately paginated",
	"GET /patients/:id/registration-reference":                                     "one exact patient registration reference; not a collection; the HTTP projection test asserts its complete three-field object",
	"GET /patients/proxy-authorities/:authority":                                   "one reviewed hospital-scoped proxy authority receipt",
	"GET /patients/my/proxy-authorities/:authority":                                "one subject-owned proxy authority receipt; collection uses ListRoute",
	"GET /patients/my/clinical-consents/:consent":                                  "one subject-owned retained declaration receipt",
	"GET /patients/sharing-recipients/:recipient":                                  "one reviewed hospital recipient binding; no collection",
	"GET /emergency/receiving/facilities/:facility":                                "one current campus revision; campus history/inbox collections are separately paginated",
	"GET /emergency/receiving/facilities/:facility/requests/:provider/:request":    "one explicitly addressed pre-alert and current decision, not a request collection",
	"GET /emergency/receiving/facilities/:facility/links/:provider/:link":          "one explicitly addressed bilateral service link and current decision",
	"GET /emergency/receiving/facilities/:facility/access/:subject":                "one current subject delegation for one receiving campus",
	"GET /emergency/crew/bases/:base/dispatches/:dispatch":                         "one offered assignment for the verified crew subject",
	"GET /emergency/crew/bases/:base/dispatches/:dispatch/receiving/:request":      "one current directed pre-alert reference for an offered assignment",
	"GET /emergency/crew/bases/:base/dispatches/:dispatch/incident":                "one audited/decrypted incident for the offered assignment; private collection discovery is denied",
	"GET /emergency/bases/:base/cases/:case/dispatch-eligibility":                  "one case assessment summary with at most eight fixed blocker codes; fleet choices are separately paginated",
	"GET /emergency/bases/:base/dispatches/:dispatch":                              "one base-scoped dispatch; dispatch queues are separately paginated",
	"GET /emergency/bases/:base/dispatches/:dispatch/receiving/:request":           "one directed pre-alert and its latest decision for one trip",
	"GET /emergency/bases/:base/receiving-links/:link":                             "one explicitly addressed bilateral service link",
	"GET /emergency/bases/:base/clinical-reviewer":                                 "one current-subject verification; no other employee or patient record",
	"GET /emergency/bases/:base/clinical-reviewers/:subject":                       "one administrator-selected subject's current verification, not a collection",
	"GET /emergency/bases/:base/access":                                            "one current-subject base grant; no other subject or clinical information",
	"GET /emergency/bases/:base/cases/:case":                                       "one audited base-scoped encrypted case; queue and timeline use cursor pagination",
	"GET /workforce/hospitals/:hospital/insights":                                  "one explicitly hospital-grant-checked snapshot, bounded to seven job categories and two employment statuses",
	"GET /medicore/hospitals/:hospital/access":                                     "the caller's own grant at one hospital; no other subject or patient data",
	"GET /billing/hospitals/:hospital/access":                                      "the caller's own billing grant at one hospital; no other subject",
	"GET /billing/hospitals/:hospital/admissions/:admission/account":               "one admission's account totals; its entries are a paginated list",
	"GET /billing/hospitals/:hospital/admissions/:admission/bills/:number":         "one bill's header and totals, either kind; its lines are a paginated list",
	"GET /billing/hospitals/:hospital/admissions/:admission/interim-bills/:number": "one interim bill's header and totals; its lines are a paginated list",
	"GET /billing/hospitals/:hospital/refund-policy":                               "the hospital's current refund approval threshold; one",
	"GET /billing/hospitals/:hospital/cash-shifts/mine":                            "the caller's own shift not yet closed; at most one",
	"GET /billing/hospitals/:hospital/cash-denominations":                          "the fixed notes and coins of the currency; 16 for INR",
	"GET /billing/hospitals/:hospital/bed-charging":                                "one hospital's bed-charging timezone; its rates are a paginated list",
	"GET /billing/hospitals/:hospital/collections/:date":                           "one hospital-local day's shifts, at most 500 (413 above), with their totals",
	"GET /billing/hospitals/:hospital/collections/:date/export.csv":                "the same day as a CSV, at most 500 shifts (413 above)",
	"GET /billing/hospitals/:hospital/gst-registration":                            "the hospital's one GST registration",
	"GET /billing/hospitals/:hospital/admissions/:admission/tax-invoices/:invoice": "one tax invoice's header and totals; its lines are a paginated list",
	"GET /billing/hospitals/:hospital/admissions/:admission/credit-notes/:note":    "one credit note's header and totals; its lines are a paginated list",
	"GET /billing/hospitals/:hospital/upi-requests/:request":                       "one UPI request's state, polled by the desk until payments answers",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/admission-occupant":        "one bed's or room's single open stay, or 404/409 ambiguous; never a collection",
	"GET /medicore/hospitals/:hospital/encounters/:id":                             "one grant-checked encounter; the hospital's encounters use cursor pagination",
	"GET /medicore/insights":                                                       "one aggregate response, maximum 366 calendar buckets and two clinical categories; no patient rows",
	"GET /pharmacy/insights":                                                       "one aggregate response, maximum 366 calendar buckets and two dispense statuses; no patient rows",
	"GET /lab/insights":                                                            "one aggregate response, maximum 366 calendar buckets and two order statuses; no patient rows",
	"GET /supply/parties/:party/access-limits":                                     "one current organisation operational access-limit policy with two bounded integer limits; immutable revisions are cursor-paginated",
	"GET /supply/parties/:party/grants/:grant":                                     "one explicitly administrator-scoped versioned grant; the directory and revisions are cursor-paginated",
	"GET /supply/parties/:party/corporate-structure":                               "one current corporate relationship with a nullable parent; revision history is paginated",
	"GET /supply/parties/:party/territories/:territory":                            "one explicitly scoped territory, capped at fifty representative references; directory and history are paginated",
	"GET /supply/parties/:party/operating-locations/:premise":                      "one authorized operating-location projection, without private address or finance fields",
	"GET /supply/parties/:party/operating-locations/:premise/bins/:bin":            "one authorized operating bin; its directory and immutable history are paginated",
	"GET /supply/parties/:party/premises/:premise/delivery-tasks/:delivery":        "one explicitly location-scoped logistics task; task directory and revisions are paginated",
	"GET /supply/parties/:party/premises/:premise/my-deliveries/:delivery":         "one current driver assignment with minimal business handoff data; assignment directory is paginated",
	"GET /supply/parties/:party/support/:support":                                  "one named scoped support request and bounded allowed-action vocabulary; directories and history are paginated",
	"GET /supply/parties/:party/support/:support/diagnostics":                      "one audited approved support observation containing only premise state and three bin counts",

	"GET /supply/parties/:party/premises/:premise/bins/:bin":                        "one grant-checked bin under an owned warehouse/depot; directory and retained revisions use cursor pagination; distributor operations spec 2026-10-17",
	"GET /supply/parties/:party/platform-identity":                                  "one current live identity observation for one grant-checked owned organisation; four source revision strings, never a directory or trading approval; ADR 0031",
	"GET /workspace/country-policies/:scope":                                        "one explicitly grant-checked country policy scope and its current eligibility decision; the scope directory is separately cursor-paginated",
	"GET /workspace/country-policies/:scope/versions/:version":                      "one immutable policy version bounded to thirty sources and eleven requirements; full version and decision histories are separately cursor-paginated",
	"GET /supply/parties/:party/licenses/:license/review":                           "one current effective licence review with at most one latest receipt and four allowed actions; full immutable history is separately cursor-paginated",
	"GET /supply/parties/:party/licenses/:license/evidence/:file/download":          "one grant-checked scanned licence evidence attachment, audited and never cached",
	"GET /supply/parties/:party/premises/:premise":                                  "one explicitly scoped organisation premise; ADR 0028",
	"GET /supply/parties/:party/licenses/:license":                                  "one private declared licence with at most four product categories; ADR 0028",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/accounts/payables/:id":      "one immutable payable with at most one hundred lines",
	"GET /supply/parties/:party":                                                    "One scoped profile with at most 20 contacts, 20 addresses and 20 tax records; ADR 0027.",
	"GET /supply/parties/:party/access":                                             "Current actor's bounded scoped role vocabulary for one profile; ADR 0027.",
	"GET /pharmacy/configuration":                                                   "one bounded shared country metadata configuration, with no legal approval or tenant records",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/access":                     "the current subject's single outlet pharmacy grant",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/overview":                   "a fixed handful of outlet counts; each count's rows are the paginated list its tile links to",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/tax-registrations/in-force": "the one registration in force today, or null; the history is the paginated collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/balance":              "one explicitly scoped location/batch quarantine balance; not a collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/reconciliation":       "one explicitly scoped location/batch period aggregate; positions and movement history are cursor-paginated",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/positions.csv":        "explicit file export; refuses more than 1000 rows or 8 MiB before sending any attachment; normal JSON positions remain cursor-paginated",
	"GET /pharmacy/pharmacies/:pharmacy/stock/positions.csv":                        "CSV export is bounded to 1000 positions and 8 MiB; larger results are refused, never truncated (#1372)",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/products/:id":     "one outlet-private product, with at most twenty composition ingredients",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/batches/:id":          "one outlet-private manufacturer lot, no child records",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet":                            "one outlet the subject may see, no child records",
	"GET /workforce/hospitals/:hospital/staff/:id/document-records":                 "one staff enrollment's bounded evidence choices: enrollment plus at most 20 credentials and 20 qualifications",
	"GET /workforce/hospitals/:hospital/staff/:id/documents/:file/classification":   "one grant-checked file's current optional classification; immutable history is separately cursor-paginated; ADR 0045",
	"GET /workforce/hospitals/:hospital/staff/:id/documents/:file/content":          "one authorized generation-pinned binary object, not a collection",
	"GET /workforce/hospitals/:hospital/staff/:id/credentials":                      "one staff member's credential validity, bounded by enrollment's 20 credentials",
	"GET /workforce/hospitals/:hospital/staff/:id/enrollment":                       "single protected staff profile, with bounded child records",
	"GET /mediconnect/account/link-requests/:request":                               "one current-subject unverified request; the collection uses ListRoute",
	"GET /mediconnect/account/link-requests/:request/review":                        "one account-owned review projection; collection is the existing request list",
	"GET /patients/sharing-notices/:notice":                                         "one immutable hospital-scoped notice receipt; not a collection",
	"GET /patients/consent-authorities/:authority":                                  "one reviewed hospital-scoped authority receipt",
	"GET /patients/my/consent-authorities/:authority":                               "one subject-owned authority receipt; collection uses ListRoute",
	"GET /patients/link-reviews/:request":                                           "one hospital-scoped review; collection uses ListRoute",
	"GET /mediconnect/notices/:notice":                                              "one retained notice; collection uses ListRoute",
	"GET /mediconnect/account/consents/:consent":                                    "one account-owned receipt; collection uses ListRoute",
	"GET /privacy/requests/:request/deadline":                                       "one case clock with at most two schema-unique escalation receipts; not a collection",
	"GET /privacy/officer":                                                          "one current accepted tenant officer",
	"GET /privacy/requests/:request":                                                "one principal-owned or current-officer case; collections use ListRoute",
	"GET /mediconnect/account":                                                      "one current-subject account, with tenant membership and subject RLS",
	"GET /workspace/branding":                                                       "single current-tenant branding document",
	"GET /workforce/workspace-context":                                              "one current-tenant onboarding-kind document; no employer or Staff collection",
	"GET /workforce/hospitals/:hospital/staff/:id":                                  "single hospital-local staff entry",
	"GET /workforce/pharmacies/:pharmacy/staff/:id":                                 "single pharmacy-local staff entry",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/enrollment":                      "single pharmacy Staff profile, with bounded child records",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/document-records":                "one pharmacy Staff enrollment's bounded evidence choices: enrollment plus at most 20 credentials and 20 qualifications",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/documents/:file/content":         "one authorized generation-pinned pharmacy Staff file, not a collection",
	"GET /workforce/pharmacies/:pharmacy/staff/:id/credentials":                     "one pharmacy Staff record's credential validity, bounded by enrollment's 20 credentials",
	"GET /workforce/pharmacies/:pharmacy/hr/credential-reminder-policy":             "single current pharmacy credential reminder policy",
	"GET /workforce/pharmacies/:pharmacy/hr/time-zone":                              "single current pharmacy HR time zone",
	"GET /reference/pings/:id":                                                      "single item, not a collection",
	"GET /patients/hospitals/:hospital/access":                                      "current principal hospital grant, not a collection",
	"GET /patients/:id":       "single item, not a collection",
	"GET /iam/roles":          "bounded: the fixed system role set",
	"GET /iam/me/tenants":     "bounded: one person's memberships",
	"GET /iam/me/permissions": "bounded: one resolved permission set",
	"GET /iam/me/profile":     "one person's profile with their roles in one tenant",
	"GET /iam/me/security":    "one current owner's native MFA policy in the verified tenant, not a collection",
	"GET /workforce/hospitals/:hospital/hr/roster-settings":                                                                   "single current hospital roster policy",
	"GET /workforce/hospitals/:hospital/hr/credential-reminder-policy":                                                        "single current hospital credential reminder policy",
	"GET /workforce/hospitals/:hospital/hr/leave-settings":                                                                    "single fixed hospital leave-year start",
	"GET /workforce/hospitals/:hospital/hr/leave-routing":                                                                     "the hospital's single current leave routing policy revision",
	"GET /workforce/hospitals/:hospital/staff/:id/leave-balances":                                                             "one staff member's balances, bounded by the hospital's leave types",
	"GET /workforce/hospitals/:hospital/hr/rosters/:id":                                                                       "single roster head; allocations are paginated separately",
	"GET /workforce/hospitals/:hospital/staff/:id/leave-requests/:request":                                                    "one request with its days in a single leave year, its bounded roster clashes and a pinned route of at most eight steps",
	"GET /workforce/hospitals/:hospital/staff/:id/leave-review-requests/:request":                                             "one pending review target, counted days within one leave year, and roster clashes capped at 1000; scoped read authorization and audits apply",
	"GET /workforce/hospitals/:hospital/staff/:id/department-leave-review-requests/:request":                                  "one pending review target in the held department subtree, counted days within one leave year, and roster clashes capped at 1000; department authorization and audits apply",
	"GET /workforce/hospitals/:hospital/hr/duty-exchanges/:exchange":                                                          "one exchange with at most its six original, replacement and restored allocations",
	"GET /workforce/hospitals/:hospital/hr/overtime/:request":                                                                 "one overtime request",
	"GET /workforce/hospitals/:hospital/hr/overtime-settings":                                                                 "the hospital's single current overtime policy revision",
	"GET /workforce/hospitals/:hospital/hr/attendance-settings":                                                               "the hospital's single current attendance policy revision",
	"GET /workforce/hospitals/:hospital/hr/attendance/punches/:punch":                                                         "one punch",
	"GET /workforce/hospitals/:hospital/hr/attendance/corrections/:correction":                                                "one correction request",
	"GET /workforce/hospitals/:hospital/hr/attendance/periods/:period":                                                        "one timesheet period",
	"GET /workforce/hospitals/:hospital/hr/attendance-totals":                                                                 "one date's aggregate counts",
	"GET /workforce/hospitals/:hospital/hr/payroll/staff/:staff/salary-assignment":                                            "one staff member's assignment with at most its current and pending revisions",
	"GET /workforce/hospitals/:hospital/hr/payroll/staff/:staff/identifiers":                                                  "one staff member's masked identifiers with at most their current and pending revisions",
	"GET /workforce/hospitals/:hospital/hr/payroll/staff/:staff/tax-declarations/:year":                                       "one staff member's masked declaration for one year with at most its current and pending revisions",
	"GET /workforce/hospitals/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/evidence":                              "one declaration revision's evidence, capped at 10 files by a database trigger",
	"GET /workforce/hospitals/:hospital/hr/payroll/staff/:staff/tax-declarations/:year/evidence/:file/content":                "one evidence file's released bytes, not a collection",
	"GET /workforce/hospitals/:hospital/hr/benefits/coverage.csv":                                                             "explicit file export; refuses more than 1000 rows or 8 MiB before sending any attachment",
	"GET /workforce/hospitals/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/evidence":               "one coverage proposal's evidence, capped at 10 files by a database trigger",
	"GET /workforce/hospitals/:hospital/staff/:id/benefit-enrollments/:enrollment/proposals/:proposal/evidence/:file/content": "one evidence file's released bytes, not a collection",
	"GET /workforce/hospitals/:hospital/staff/:id/attendance":                                                                 "one person's derived days over a bounded range of at most 42 days",
	"GET /workforce/pharmacies/:pharmacy":                                                                                     "one standalone pharmacy's employer registration",
	"GET /workforce/hospitals/:hospital":                                                                                      "one hospital the subject holds a grant on, not a collection",
	"GET /pharmacy/pharmacies/:pharmacy":                                                                                      "one visible pharmacy organisation, not a collection",

	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/stocktakes/:stocktake":                                                                   "one sealed count header with at most 100 selected product references; snapshot buckets and count history are not embedded",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/stocktakes/:stocktake/counts/:command":                                                   "one immutable original count-command receipt with at most 100 observations, not a command collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/stocktakes/:stocktake/decisions/:command":                                                "one immutable decision-command receipt with scalar posting totals, not a decision collection",
	"GET /pharmacy/pharmacies/:pharmacy/outlets/:outlet/stock/stocktakes/:stocktake/register.csv":                                                      "explicit complete register export; refuses more than 10000 buckets or 8 MiB before any attachment, never truncates; JSON lists and buckets remain cursor-paginated",
	"GET /pharmacy/pharmacies/:pharmacy/operating-locations/:outlet/stocktakes/:stocktake":                                                             "one reviewed count header with at most 100 selected products; lines and history are not embedded",
	"GET /pharmacy/pharmacies/:pharmacy/operating-locations/:outlet/stocktakes/:stocktake/counts/:command":                                             "one original Staff/account-bound receipt with at most 100 observations, not a collection",
	"GET /pharmacy/pharmacies/:pharmacy/operating-locations/:outlet/stocktakes/:stocktake/decisions/:command":                                          "one original Staff/account-bound decision receipt with scalar totals, not a collection",
	"GET /pharmacy/pharmacies/:pharmacy/operating-locations/:outlet/stocktakes/:stocktake/register.csv":                                                "complete reviewed register export; refuses more than 10000 rows or 8 MiB before disclosure, with audited provenance; JSON lists and lines are cursor-paginated",
	"GET /pharmacy/hospitals/:hospital/departments/:department/pharmacies/:pharmacy/outlets/:outlet/stocktakes/:stocktake":                             "one reviewed count header with at most 100 selected products; lines and history are not embedded",
	"GET /pharmacy/hospitals/:hospital/departments/:department/pharmacies/:pharmacy/outlets/:outlet/stocktakes/:stocktake/counts/:command":             "one original Staff/account-bound receipt with at most 100 observations, not a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/pharmacies/:pharmacy/outlets/:outlet/stocktakes/:stocktake/decisions/:command":          "one original Staff/account-bound decision receipt with scalar totals, not a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/pharmacies/:pharmacy/outlets/:outlet/stocktakes/:stocktake/register.csv":                "complete reviewed register export; refuses more than 10000 rows or 8 MiB before disclosure, with audited provenance; JSON lists and lines are cursor-paginated",
	"GET /pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/ward-indent-occupant":                                                   "one bed or room lookup that reads at most 2 stays and refuses an ambiguous room, not a collection",
	"GET /pharmacy/hospitals/:hospital/departments/:department/outlets/:outlet/ward-indents/:indent":                                                   "one indent with at most 50 requested lines, not a collection",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/transmissions/:transmission":             "one immutable preparation receipt by exact source/order/command with current transmission read duty and committed audit; no history or attempt collection and no dispatch status",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-workplace":                                   "one exact source-authorized workplace name/timezone projection with current selection duty and committed read audit; no collection",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-connections/:connection":                     "one exact source-bound private configuration latest revision under current read duty and committed audit; connection choice collections remain cursor-paginated",
	"GET /supply/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-connections/:connection/revisions/:revision": "one exact immutable private configuration revision by connection and revision number under current read duty and audit; no history collection",
}

// TestEveryCollectionGETIsPaginated is the one hole platform.ListRoute's
// type signature cannot close (D4): nothing stops a handler registering
// a collection through plain g.GET instead. This test is the CI
// backstop — every GET route must either be registered through
// platform.ListRoute or be named in unpaginatedGETAllowlist with a
// reason.
func TestEveryCollectionGETIsPaginated(t *testing.T) {
	var offenders []string
	for _, rt := range allDeclaredRoutes(t) {
		if rt.Method != http.MethodGet || rt.Paginated {
			continue
		}
		key := rt.Method + " " + rt.Path
		if _, allowed := unpaginatedGETAllowlist[key]; allowed {
			continue
		}
		offenders = append(offenders, key)
	}
	require.Empty(t, offenders,
		"these GET routes return a collection without a cursor and will truncate silently (#816): "+
			"register them through platform.ListRoute, or add them to unpaginatedGETAllowlist with a reason")
}

// withAdminAllowlist is exactly the files permitted to call
// tenantdb.DB.WithAdmin — the reconciler (its one legitimate whole-system
// caller), the outbox dispatcher (#835 Task 1 — draining outbox_events
// across every tenant is its one job, and RLS on that table since
// 0002_events_outbox_tenant would otherwise blind it, see drainOnce's
// comment in pkg/events/bus.go), the outbox/ledger pruner (#835 Task 2 —
// Prune must run on the admin pool or a DELETE under WithSystem matches
// zero rows across every tenant and reports success, see Prune's comment
// in pkg/events/retention.go), and pkg/tenantdb itself (the method's own
// definition and its direct test). Extending this list is a real
// RLS-bypass decision, not a convenience; it belongs in code review, not a
// casual addition here.
//
// cmd/bootstrap/main_test.go is the one _test.go entry, and it is here for
// the opposite reason to the others: not because the code under test needs
// the bypass, but because the ASSERTIONS do. cmd/bootstrap/main.go itself
// uses WithTenant — deliberately, so its write is scoped by the RLS policy
// rather than exempt from it. Its tests then check that a rejected input
// left NO row behind, and under WithTenant a row written to the wrong
// tenant is invisible, so require.Empty would pass on exactly the bug it
// guards. Reading back on the admin pool is what lets those assertions
// fail. The _test.go suffix is not itself a reason for an entry here: a
// test that uses WithAdmin to SET UP request-path behaviour is hiding the
// same bypass this rule exists to surface, which is why test files are
// allowlisted one at a time rather than excluded as a class.
var withAdminAllowlist = map[string]bool{
	// Operator-only manual source import has no request route. The application
	// role cannot bootstrap assurance; tests exercise the actual owner boundary.
	"cmd/manual-person-source/main.go":                 true,
	"internal/modules/iam/manual_person_store_test.go": true,
	// #894 emptied this of its cross-tenant callers. reconcile.go,
	// events/bus.go and events/retention.go were all here because they
	// must read across tenants — which WithAdmin never actually did, since
	// it connects as the schema owner and FORCE RLS binds the owner. They
	// use WithAllTenants now; see withAllTenantsAllowlist below.
	//
	// The tagged performance fixture alone needs DDL authority to seed synthetic
	// terminal history and analyze its indexes. Its assertions use the application
	// role under FORCE RLS; this permits no runtime request-path caller.
	"internal/modules/emergency/query_plan_test.go": true,
	// The billing position test removes one account's position, as an
	// account from before positions were kept has none, to prove the billing
	// worker fills it in. Disabling the retention trigger needs the owner.
	"internal/modules/billing/desk_test.go": true,
	// pkg/tenantdb migration/lint plumbing remains covered by withAdminAllowedDir.
}

// withAllTenantsAllowlist names the files permitted to call
// tenantdb.DB.WithAllTenants — the system pool, whose role holds
// BYPASSRLS and is the only way to cross tenant boundaries.
//
// These three are the whole-system operations that have no single tenant
// to scope to: the authorization reconciler, the outbox dispatcher, and
// the outbox/ledger pruner. Each enumerates every tenant's rows in one
// pass by definition.
//
// This list is a tighter control than the one it replaces, and should stay
// that way: WithAdmin's privilege was ambient (owner rights on a pool used
// for migrations), whereas this one is a single role attribute that exists
// for these three callers alone. Adding a file here is an RLS-bypass
// decision and belongs in code review, not a casual addition.
var withAllTenantsAllowlist = map[string]bool{
	// #1227: bounded contact expiry maintenance, invoked only by the retention binary; never a request handler.
	"internal/modules/emergency/retention.go": true,
	"internal/platform/reconcile.go":          true,
	// #1386 C-4a: the payments poller finds due intents across tenants. It
	// reads only (tenant_id, id) — the system role holds SELECT on just
	// those columns and next_check_at — and checks each under WithTenant.
	"internal/modules/payments/reconciler.go":           true,
	"internal/modules/pharmacy/affiliation_delivery.go": true,
	// #1637/#1653: finds hospitals with an unannounced name version or an unconfirmed one due again; reads ids, versions and
	// next_attempt_at only, each is announced or re-sent under WithTenant.
	"internal/modules/workforce/hospital_names.go":                    true,
	"internal/modules/patientmaster/pharmacy_affiliation_delivery.go": true,
	// #197: the bed census finds due stays and unapplied setup across
	// tenants by key columns alone, and reconciles each under WithTenant.
	"internal/modules/billing/bed_days.go": true,
	// #855 I2/I3: the staff account unlock reconciler finds due, unsettled
	// unlock intents across tenants. The system role holds SELECT on just
	// (tenant_id, command_id, next_attempt_at) of the schedule and
	// (tenant_id, command_id) of the outcomes; each intent is then read and
	// settled read-only from the owner under its own WithTenant.
	"internal/modules/iam/staff_account_unlock.go": true,
	// #1948: the staff sign-in invitation reconciler finds due invitations
	// across tenants (a lost owner answer or an acceptance outside the setup
	// proxy belongs to no request, so there is no tenant to scope to). The
	// system role holds SELECT on just (tenant_id, id, state,
	// next_attempt_at); each invitation is then read and settled under its
	// own WithTenant, never sending an owner mutation the administrator did
	// not request.
	"internal/modules/iam/staff_login_invitation_reconciler.go": true,
	"pkg/events/bus.go":       true,
	"pkg/events/retention.go": true,
	// The one _test.go entry, here because the ASSERTIONS need the bypass
	// rather than the code under test. cmd/bootstrap/main.go uses
	// WithTenant — its write is scoped by the policy, not exempt from it —
	// and its tests then check that a rejected input left NO row behind.
	// Under WithTenant a row written to the wrong tenant is invisible, so
	// require.Empty would pass on precisely the bug it guards. The
	// _test.go suffix is not itself a reason for an entry: a test using a
	// privileged pool to SET UP request-path behaviour hides the same
	// bypass this rule exists to surface, which is why test files are
	// allowlisted one at a time.
	"cmd/bootstrap/main_test.go": true,
}

// withAdminAllowedDir reports whether path sits under a directory that's
// wholesale allowed to call WithAdmin.
func withAdminAllowedDir(path string) bool {
	return strings.HasPrefix(path, "pkg/tenantdb/")
}

// sourceReferencesWithAdmin parses src as Go source and reports whether
// it contains any selector expression whose field/method name is
// "WithAdmin" — whether invoked as a call (db.WithAdmin(ctx, fn)) or
// referenced bare as a method value (f := db.WithAdmin). A plain text
// scan for the literal ".WithAdmin(" call substring — this function's
// predecessor — misses the second form entirely: assigning the method
// value to a variable and calling that variable instead leaves no
// ".WithAdmin(" substring anywhere in the source, even though the
// resulting call still runs on the RLS-bypassing admin pool. Matching
// via go/ast instead of go/parser's token stream means both forms
// resolve to the same *ast.SelectorExpr node regardless of how the call
// is eventually invoked.
func sourceReferencesMethod(src []byte, method string) (bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == method {
			found = true
		}
		return true
	})
	return found, nil
}

// sourceReferencesWithAdmin is retained as a named wrapper because its
// own table-driven unit test below documents the two call shapes this
// must catch, and that documentation is about WithAdmin specifically.
func sourceReferencesWithAdmin(src []byte) (bool, error) {
	return sourceReferencesMethod(src, "WithAdmin")
}

// privilegedPoolRule describes one "this method may only be called from
// these files" check. Both pool bypasses are expressed through it so the
// two rules cannot drift apart in how they scan, only in what they allow.
type privilegedPoolRule struct {
	method    string
	allowlist map[string]bool
	allowDir  func(string) bool
	message   string
}

// assertPoolMethodIsAllowlisted walks the backend and fails for any file
// outside the rule's allowlist that references the method at all — as a
// call or as a bare method value.
func assertPoolMethodIsAllowlisted(t *testing.T, rule privilegedPoolRule) {
	t.Helper()
	root := "../.."
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// archtest's own source necessarily mentions these names (the
		// checks, the allowlists, the doc comments); excluding the package
		// avoids that self-match rather than allowlisting it, which would
		// otherwise read as "archtest may call them".
		if strings.HasPrefix(rel, "internal/archtest/") {
			return nil
		}
		if rule.allowlist[rel] || (rule.allowDir != nil && rule.allowDir(rel)) {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found, err := sourceReferencesMethod(src, rule.method)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		if found {
			t.Errorf("%s references %s. %s", rel, rule.method, rule.message)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
}

// TestWithAllTenantsIsOnlyCalledFromTheAllowlist guards the system pool,
// which is the codebase's ONLY actual RLS bypass since #894.
//
// It matters more than the WithAdmin rule it sits beside, because this
// privilege really works: a handler that reached for WithAllTenants would
// genuinely serve every tenant's rows, whereas the same mistake with
// WithAdmin merely returned nothing. The rule that was load-bearing in
// intention is now load-bearing in fact.
func TestWithAllTenantsIsOnlyCalledFromTheAllowlist(t *testing.T) {
	assertPoolMethodIsAllowlisted(t, privilegedPoolRule{
		method:    "WithAllTenants",
		allowlist: withAllTenantsAllowlist,
		allowDir:  withAdminAllowedDir, // pkg/tenantdb/ owns the method and its tests
		message: "That runs on the system pool, whose role holds BYPASSRLS, so it sees " +
			"every tenant's rows in every table. Request-path code must use WithTenant. " +
			"If you genuinely need a whole-system read, bring it to review — don't add " +
			"this file to withAllTenantsAllowlist in arch_test.go on your own.",
	})
}

// TestWithAdminIsOnlyCalledFromTheAllowlist guards the one RLS bypass in
// the codebase the same way module isolation and route permissions are
// guarded: mechanically, not by convention. tenantdb.DB.WithAdmin runs on
// the admin pool, which is not subject to RLS at all — a request handler
// that reached for it, even by copy-pasting the reconciler's call, would
// see every tenant's rows. WithTenant is the only path request handlers
// may use; a genuine cross-tenant read belongs in review, not in an
// expanded allowlist.
func TestWithAdminIsOnlyCalledFromTheAllowlist(t *testing.T) {
	root := "../.."
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// archtest's own source necessarily mentions "WithAdmin" (this
		// very check, its allowlist, its doc comments); excluding the
		// package avoids that self-match rather than allowlisting it,
		// which would otherwise read as "archtest may call WithAdmin".
		if strings.HasPrefix(rel, "internal/archtest/") {
			return nil
		}
		if withAdminAllowlist[rel] || withAdminAllowedDir(rel) {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found, err := sourceReferencesWithAdmin(src)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		if found {
			t.Errorf("%s references WithAdmin (as a call or a bare method value), which bypasses "+
				"RLS entirely and sees every tenant's rows. Request-path code must use WithTenant. "+
				"If you genuinely need a cross-tenant read, bring it to review — don't add this "+
				"file to withAdminAllowlist in arch_test.go on your own.", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}

// TestSourceReferencesWithAdminCatchesMethodValues is the discriminating
// test for the hardening itself: a fixture using db.WithAdmin as a bare
// method value (f := db.WithAdmin), with no ".WithAdmin(" substring
// anywhere in the source, is exactly the shape the old
// strings.Contains(src, ".WithAdmin(") scan would have let through
// silently. It must be caught alongside the ordinary call-syntax case,
// and ordinary source with no WithAdmin reference at all must still pass
// clean.
func TestSourceReferencesWithAdminCatchesMethodValues(t *testing.T) {
	const methodValueFixture = `package fixture

func evade(db *DB) func(func()) {
	// The call happens through f below, never spelled out as a direct
	// method call on db.
	f := db.WithAdmin
	return func(fn func()) { f(nil, fn) }
}
`
	const callSyntaxFixture = `package fixture

func direct(db *DB) {
	db.WithAdmin(nil, func() {})
}
`
	const cleanFixture = `package fixture

func direct(db *DB) {
	db.WithTenant(nil, "t", func() {})
}
`
	tests := []struct {
		name string
		src  string
		want bool
	}{
		{"method value evades text scan but not AST", methodValueFixture, true},
		{"ordinary call syntax", callSyntaxFixture, true},
		{"no WithAdmin reference at all", cleanFixture, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The old check this replaces: a literal substring scan for
			// the call-syntax pattern. Asserting it disagrees with the
			// method-value case is what proves that fixture would have
			// evaded the pre-hardening test.
			oldCheckWouldCatch := strings.Contains(tt.src, ".WithAdmin(")

			got, err := sourceReferencesWithAdmin([]byte(tt.src))
			if err != nil {
				t.Fatalf("sourceReferencesWithAdmin: %v", err)
			}
			if got != tt.want {
				t.Errorf("sourceReferencesWithAdmin() = %v, want %v", got, tt.want)
			}
			if tt.name == "method value evades text scan but not AST" && oldCheckWouldCatch {
				t.Fatalf("fixture no longer proves the hardening: the old substring scan would already catch it")
			}
		})
	}
}

// NewBusInNamespace exists so many tests can share one NATS server; it is
// not a deployment knob. A non-empty namespace renames the stream and
// prefixes every subject, so production code calling it would quietly
// publish into a subject space nothing consumes — a silent outage rather
// than a failure. Tests may call it freely; shipped code may not.
func TestNewBusInNamespaceIsTestOnly(t *testing.T) {
	root := "../.."
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// The declaration itself, and this check's own description of it.
		if rel == "pkg/events/bus.go" || strings.HasPrefix(rel, "internal/archtest/") {
			return nil
		}
		// Test-support packages are not _test.go files but never ship:
		// nothing under cmd/ imports them, so they are the intended
		// callers. Narrowing the rule to shipped code is the point —
		// this guards deployment, not the word itself.
		if strings.HasPrefix(rel, "internal/testinfra/") || strings.HasPrefix(rel, "internal/testutil/") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(src), "NewBusInNamespace") {
			t.Errorf("%s calls events.NewBusInNamespace, which is test-only. Production code "+
				"must use events.NewBus: a namespace renames the stream and prefixes every "+
				"subject, so consumers would silently stop seeing events.", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}

// TestSourceCallsGormOpenDetectsBothSpellings is the discriminating test for
// the detector itself. A plain text scan for "gorm.Open(" misses the aliased
// import form, which compiles and runs identically. Both must be caught, and
// source that merely mentions a different Open must pass clean.
func TestSourceCallsGormOpenDetectsBothSpellings(t *testing.T) {
	const plainFixture = `package fixture

import "gorm.io/gorm"

func f(d gorm.Dialector) { gorm.Open(d) }
`
	const aliasedFixture = `package fixture

import g "gorm.io/gorm"

func f(d g.Dialector) { g.Open(d) }
`
	const cleanFixture = `package fixture

import "os"

func f() { os.Open("x") }
`
	tests := []struct {
		name string
		src  string
		want bool
	}{
		{"plain gorm.Open", plainFixture, true},
		{"aliased import still resolves to the gorm package", aliasedFixture, true},
		{"an unrelated Open is not a match", cleanFixture, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := sourceCallsGormOpen([]byte(tc.src))
			if err != nil {
				t.Fatalf("parse fixture: %v", err)
			}
			if got != tc.want {
				t.Errorf("sourceCallsGormOpen = %v, want %v", got, tc.want)
			}
		})
	}
}

// gormOpenAllowlist is exactly the files permitted to call gorm.Open.
// Every call site decides, in its gorm.Config, whether GORM's logger
// echoes executed SQL — and GORM inlines parameter values into that SQL,
// so a non-silent pool is a full patient-data dump on the error and
// slow-query paths. Keeping the set of call sites to two means the
// decision is reviewable; adding a third is a PHI decision, not a
// convenience, and belongs in review rather than in this map.
var gormOpenAllowlist = map[string]bool{
	"pkg/tenantdb/db.go":                    true,
	"internal/testinfra/containers_test.go": true,
}

// sourceCallsGormOpen parses src and reports whether it calls Open on the
// gorm package, under whatever local name the file imports it as. Matching
// on the import path rather than the literal identifier "gorm" is what
// makes an aliased import (`import g "gorm.io/gorm"`, then `g.Open(...)`)
// resolve the same as the ordinary spelling; a text scan for "gorm.Open("
// would see nothing there at all.
func sourceCallsGormOpen(src []byte) (bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	names := map[string]bool{}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != "gorm.io/gorm" {
			continue
		}
		if imp.Name != nil {
			names[imp.Name.Name] = true
		} else {
			names["gorm"] = true
		}
	}
	if len(names) == 0 {
		return false, nil
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Open" {
			return true
		}
		if ident, ok := sel.X.(*ast.Ident); ok && names[ident.Name] {
			found = true
		}
		return true
	})
	return found, nil
}

// finalizeEndpointPath is the Zitadel OIDC endpoint that turns a session
// into an authorization code. A POST here IS the completion of a login.
const finalizeEndpointPath = "/v2/oidc/auth_requests/"

// finalizeCallSite is the one file permitted to POST to that endpoint.
// Not a map like the other allowlists in this file: the whole control is
// that the set has exactly one element, so there is nothing here for a
// contributor to append to.
const finalizeCallSite = "internal/modules/iam/loginclient/client.go"

// fileStringConsts collects every file-level `const`/`var` bound directly
// to a string literal, so the path can be recognised when it has been
// lifted out of the call into a named constant. Without this the detector
// keys on the literal text at the call site, and `const p =
// "/v2/oidc/auth_requests/"` followed by `http.NewRequest(http.MethodPost,
// base+p+id, …)` — an ordinary, entirely innocent-looking refactor —
// becomes invisible to it.
//
// It resolves one level, not arbitrary constant expressions: a path
// assembled from two concatenated constants would still evade this. That
// bound is deliberate (a full constant folder here would be its own source
// of bugs) and it is why unexporting finalize, not this test, is the
// primary control — see TestFinalizeCallSiteIsUnique.
func fileStringConsts(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				if s, err := strconv.Unquote(lit.Value); err == nil {
					out[name.Name] = s
				}
			}
		}
	}
	return out
}

// stringValue returns the string e denotes, if it denotes one directly: a
// string literal, or an identifier bound to one by consts.
func stringValue(e ast.Expr, consts map[string]string) (string, bool) {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(v.Value)
		return s, err == nil
	case *ast.Ident:
		s, ok := consts[v.Name]
		return s, ok
	}
	return "", false
}

// exprMentions reports whether e, anywhere inside it, denotes a string
// containing want. It recurses because the real call site builds its path
// by concatenation — `"/v2/oidc/auth_requests/" + url.PathEscape(id)` — so
// the string is never the argument node itself.
func exprMentions(e ast.Expr, want string, consts map[string]string) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		expr, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if s, ok := stringValue(expr, consts); ok && strings.Contains(s, want) {
			found = true
		}
		return true
	})
	return found
}

// exprIsPOST reports whether e denotes the POST method — the
// http.MethodPost constant (matched on the selector name, which is
// unambiguous under any import alias), the bare "POST" string that
// http.NewRequest is just as happy to take, or a local constant bound to
// either.
func exprIsPOST(e ast.Expr, consts map[string]string) bool {
	if sel, ok := e.(*ast.SelectorExpr); ok && sel.Sel.Name == "MethodPost" {
		return true
	}
	s, ok := stringValue(e, consts)
	return ok && s == http.MethodPost
}

// callIsPOST reports whether call issues a POST, by either route: a method
// ARGUMENT (http.NewRequest(http.MethodPost, …), c.do(ctx,
// http.MethodPost, …)) or a method-named CALLEE, where POST is in the
// helper's name and there is no method argument at all — http.Post(url,
// …), hc.Post(…), resty's .Post(…). Keying only on the argument, as the
// first version of this test did, meant http.Post reached the finalize
// endpoint completely undetected: the single most natural way to write the
// bypass was the one shape the control could not see.
func callIsPOST(call *ast.CallExpr, consts map[string]string) bool {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		switch sel.Sel.Name {
		case "Post", "PostForm":
			return true
		}
	}
	for _, arg := range call.Args {
		if exprIsPOST(arg, consts) {
			return true
		}
	}
	return false
}

// sourcePostsToFinalizeEndpoint parses src and reports whether it contains
// a single call expression that both issues a POST and carries the
// finalize endpoint path. Requiring both in the SAME call is what keeps
// this from firing on code that merely mentions the path, while catching
// every spelling of the call the detector's own fixtures exercise
// (TestSourcePostsToFinalizeEndpointCatchesEvasions).
func sourcePostsToFinalizeEndpoint(src []byte) (bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	consts := fileStringConsts(f)
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if !callIsPOST(call, consts) {
			return true
		}
		for _, arg := range call.Args {
			if exprMentions(arg, finalizeEndpointPath, consts) {
				found = true
			}
		}
		return true
	})
	return found, nil
}

// TestSourcePostsToFinalizeEndpointCatchesEvasions is the discriminating
// test for the detector itself, and it exists because the first version of
// this control did NOT hold the line it claimed: review probed it and
// found http.Post and a hoisted path constant both passed straight
// through, while a harmless httptest.NewRequest in a _test.go was flagged.
// The mutation that was supposed to have proven the detector — a
// http.NewRequest("POST", literal+id, …) probe — differed from the real
// call only in the helper's name, not in either feature the detector keys
// on, so it proved nothing. These fixtures are the shapes that actually
// evaded it.
func TestSourcePostsToFinalizeEndpointCatchesEvasions(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want bool
	}{
		{"the real call shape: method argument plus a literal path", `package fixture

func f(c *C, ctx Ctx, id string) { c.do(ctx, http.MethodPost, "/v2/oidc/auth_requests/"+id, nil) }
`, true},
		{"http.Post has no method argument at all", `package fixture

func f(base, id string) { http.Post(base+"/v2/oidc/auth_requests/"+id, "application/json", nil) }
`, true},
		{"path hoisted into a file-level const", `package fixture

const finalizePath = "/v2/oidc/auth_requests/"

func f(base, id string) { http.NewRequest(http.MethodPost, base+finalizePath+id, nil) }
`, true},
		{"both evasions at once", `package fixture

const finalizePath = "/v2/oidc/auth_requests/"

func f(hc *http.Client, base, id string) { hc.Post(base+finalizePath+id, "application/json", nil) }
`, true},
		{"a bare POST string rather than the constant", `package fixture

func f(base, id string) { http.NewRequest("POST", base+"/v2/oidc/auth_requests/"+id, nil) }
`, true},
		{"reading the auth request is a GET, not a completion", `package fixture

func f(c *C, ctx Ctx, id string) { c.do(ctx, http.MethodGet, "/v2/oidc/auth_requests/"+id, nil) }
`, false},
		{"a fake Zitadel that only mentions the path is not a call site", `package fixture

func handler(w W, r *R) {
	if r.Method == http.MethodPost && r.URL.Path == "/v2/oidc/auth_requests/V2_1" {
		w.Write(nil)
	}
}
`, false},
		{"POSTing somewhere else entirely", `package fixture

func f(c *C, ctx Ctx) { c.do(ctx, http.MethodPost, "/v2/sessions", nil) }
`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := sourcePostsToFinalizeEndpoint([]byte(tc.src))
			if err != nil {
				t.Fatalf("parse fixture: %v", err)
			}
			if got != tc.want {
				t.Errorf("sourcePostsToFinalizeEndpoint = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestFinalizeCallSiteIsUnique is the CI half of spec D4's structural
// control; the other half is that loginclient.finalize is unexported, so
// the only way to reach it from outside the package is through one of the
// package's own sufficiency decisions — CompleteIfSufficient, (#867)
// CompleteAfterFactor or (#856) CompleteAfterPasswordChange.
// finalize additionally requires a `sufficient` witness parameter that
// only those three functions construct (see
// internal/modules/iam/loginclient/sufficiency.go and
// TestSufficientWitnessConstructionIsPinned below, which is this same
// kind of control applied one level up, to witness construction rather
// than to the wire POST itself).
//
// Unexporting alone does not stop someone writing a fresh POST to the same
// endpoint in a handler, and that is the dangerous shape: the spike (§2,
// docs/superpowers/spikes/2026-08-16-zitadel-login-client.md) proved
// Zitadel returns HTTP 200 and a valid authorization code for a
// password-only session even under a forceMfa policy. A second call site
// would therefore work perfectly — while silently skipping the factor
// every user was supposed to present. Nothing observable would be wrong,
// which is exactly why the control has to be mechanical.
//
// Two boundaries this does NOT cover, stated so nobody reads it as more
// than it is:
//
//   - _test.go files are excluded. Test code does not ship, and a handler
//     test legitimately stands up a fake Zitadel that receives this exact
//     POST — flagging those would block Task 4 while protecting nothing.
//
//   - The walk roots at backend/, so this proves the finalize call is
//     unique WITHIN backend/ — not within the repository. A Next.js
//     route handler in apps/shell could POST the endpoint directly with
//     the login client PAT and this test would never see it. Nothing in
//     the frontend does today; closing that properly means keeping the
//     PAT out of the frontend's reach, which is a deployment/config
//     control, not a Go arch test.
//
//     There IS one known call site outside the walk, and it is accepted
//     rather than overlooked: scripts/lib/zitadel.mjs's
//     `passwordLoginIDToken` POSTs the same endpoint with the
//     login-client PAT to mint an ID token for LOCAL DEV VERIFICATION.
//     It is not production code, ships in no image, and is not reachable
//     from a request — but it is a real second place the finalize call
//     is spelled out, so this test's guarantee must be read as "exactly
//     one call site in backend/", never as "nothing outside
//     CompleteIfSufficient finalises an auth request anywhere in this
//     repo". Extending the walk to .mjs would flag that script on its
//     first run and teach the next person to add an allowlist entry,
//     which is a worse control than stating the boundary plainly here.
func TestFinalizeCallSiteIsUnique(t *testing.T) {
	root := "../.."
	var callSites []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// archtest's own source necessarily spells the endpoint out (this
		// check, its constants, its doc comments). Excluding the package
		// avoids the self-match rather than allowlisting it, which would
		// otherwise read as "archtest may finalize logins".
		if strings.HasPrefix(rel, "internal/archtest/") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		posts, err := sourcePostsToFinalizeEndpoint(src)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		if posts {
			callSites = append(callSites, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
	require.ElementsMatch(t, []string{finalizeCallSite}, callSites,
		"the OIDC finalize call must stay behind a sufficiency decision (CompleteIfSufficient, CompleteAfterFactor or "+
			"CompleteAfterPasswordChange, spec D4) — "+
			"Zitadel does not enforce forceMfa for a login client")
}

// sufficientWitnessTypeName is the unexported type
// (internal/modules/iam/loginclient/sufficiency.go) finalize requires a
// parameter of, so that constructing one is a precondition the compiler
// enforces rather than a convention. See that file's own doc comment on
// `sufficient` for why the type alone is not a complete control: Go
// permits the zero-value composite literal `sufficient{}` from anywhere
// in the defining package, so nothing stops a copy-paste of
// `c.finalize(ctx, authRequestID, s, sufficient{})` into a brand-new,
// check-free function — that compiles, and TestFinalizeCallSiteIsUnique
// above does not catch it, because it matches POSTs to the finalize
// endpoint, not constructions of this witness type. This is that missing
// half: the same file-grained pinning TestFinalizeCallSiteIsUnique does
// for the wire call, applied to `sufficient{` construction instead.
const sufficientWitnessTypeName = "sufficient"

// sufficientWitnessCallSite is the one file permitted to construct a
// `sufficient` value: CompleteIfSufficient, CompleteAfterFactor and (#856)
// CompleteAfterPasswordChange all live here, and each must run its own classification
// (classifyEnrolledMethods, loginPolicy, SessionFactors as applicable)
// before doing so. Like finalizeCallSite, this is deliberately not a map
// — the whole control is that the set has exactly one element.
const sufficientWitnessCallSite = "internal/modules/iam/loginclient/sufficiency.go"

// sourceConstructsSufficientWitness reports whether src contains a
// composite literal of the unexported `sufficient` type — `sufficient{}`
// or `sufficient{...}`, however many fields it later grows. It resolves
// the type by NAME only, the same one-level-of-honesty
// fileStringConsts/exprMentions above operate at: a value constructed via
// a local alias (`type s = sufficient; s{}`) would evade this, but that
// is a far more conspicuous rewrite than a straight copy-paste and is not
// a shape this codebase's Go style uses anywhere today.
func sourceConstructsSufficientWitness(src []byte) (bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if ident, ok := lit.Type.(*ast.Ident); ok && ident.Name == sufficientWitnessTypeName {
			found = true
		}
		return true
	})
	return found, nil
}

// sufficientWitnessConstructingFuncNames reports the name of every
// top-level function in src whose body constructs a `sufficient{...}`
// composite literal — the FUNCTION-granular half of
// TestSufficientWitnessConstructionIsPinned (#867 Task 4 fix round 2,
// Finding M6). sourceConstructsSufficientWitness above, and the
// file-level walk that uses it, only prove WHICH FILE constructs a
// witness — sufficientWitnessCallSite names sufficiency.go as a WHOLE
// file, so a brand-new, check-free function added INSIDE that same file
// would construct `sufficient{}` and pass that check silently, the
// identical gap TestFinalizeCallSiteIsUnique's file-level pinning has
// for the wire call one level down. This walks each FuncDecl's body
// independently (rather than the whole file in one ast.Inspect pass, the
// way sourceConstructsSufficientWitness does) so a construction can be
// attributed to the SPECIFIC enclosing function, and
// TestSufficientWitnessConstructionIsPinned can assert the exact set of
// functions rather than merely the file.
func sufficientWitnessConstructingFuncNames(src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		constructs := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if ident, ok := lit.Type.(*ast.Ident); ok && ident.Name == sufficientWitnessTypeName {
				constructs = true
			}
			return true
		})
		if constructs {
			seen[fn.Name.Name] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// TestSufficientWitnessConstructionIsPinned is the CI half of the control
// finalize's `sufficient` parameter starts (see that type's doc comment,
// sufficiency.go): the parameter stops an accidental omission at compile
// time, but nothing in the language stops a deliberate or copy-pasted
// `sufficient{}` from being handed to finalize without ever calling
// classifyEnrolledMethods/loginPolicy/SessionFactors first. This test is
// the mechanical backstop for exactly that gap — the same shape as
// TestFinalizeCallSiteIsUnique, aimed one level up.
//
// Same two boundaries as TestFinalizeCallSiteIsUnique, for the same
// reasons: _test.go files are excluded (client_test.go's two direct unit
// tests of finalize legitimately construct `sufficient{}` to test its
// wire behavior in isolation — see TestFinalizeReturnsCallbackURL and
// TestFinalizeEscapesAdversarialAuthRequestID), and the walk roots at
// backend/, so this proves uniqueness within backend/ only.
func TestSufficientWitnessConstructionIsPinned(t *testing.T) {
	root := "../.."
	var callSites []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// archtest's own source necessarily spells the type name out (this
		// check, its constants, its doc comments). Excluding the package
		// avoids the self-match rather than allowlisting it.
		if strings.HasPrefix(rel, "internal/archtest/") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		constructs, err := sourceConstructsSufficientWitness(src)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		if constructs {
			callSites = append(callSites, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
	// FILE-granular: no file other than sufficientWitnessCallSite may
	// construct a `sufficient{}` witness at all. This alone does NOT
	// prove the claim its message used to make ("...inside
	// sufficiency.go's OWN EVALUATION FUNCTIONS") — a check-free function
	// added INSIDE sufficiency.go would satisfy this exact assertion.
	// See the FUNCTION-granular assertion immediately below, which is
	// what actually proves that stronger claim (#867 Task 4 fix round 2,
	// Finding M6: the message must not claim more than the test enforces).
	require.ElementsMatch(t, []string{sufficientWitnessCallSite}, callSites,
		"a sufficient{} witness must only be constructed inside sufficiency.go (#867 fix round 2, Finding B) — "+
			"finalize's witness parameter alone does not stop a copy-pasted, check-free construction of one")

	// FUNCTION-granular: within that one permitted file, a witness may
	// ONLY be constructed inside CompleteIfSufficient, CompleteAfterFactor
	// or (#856) CompleteAfterPasswordChange — the three functions that
	// actually run classifyEnrolledMethods/loginPolicy/SessionFactors and
	// the password gate before constructing one. Without this second assertion, a THIRD,
	// check-free function added to sufficiency.go (e.g. a future
	// convenience wrapper that skips the checks) would pass the
	// file-granular assertion above silently — exactly the gap Finding
	// M6 identified.
	sufficiencySrc, err := os.ReadFile(filepath.Join(root, sufficientWitnessCallSite))
	require.NoError(t, err)
	funcs, err := sufficientWitnessConstructingFuncNames(sufficiencySrc)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"CompleteIfSufficient", "CompleteAfterFactor", "CompleteAfterPasswordChange"}, funcs,
		"a sufficient{} witness must only be constructed inside sufficiency.go's CompleteIfSufficient, "+
			"CompleteAfterFactor or CompleteAfterPasswordChange (#867 Task 4 fix round 2, Finding M6; #856) — "+
			"a new function added anywhere else "+
			"in this file, check-free, must not be able to construct one undetected")
}

// TestLoginClientExposesOnlyAnOrgScopedPolicyRead pins #913's fix and #917's
// follow-through at the level of the client's API rather than one file's
// source. A login policy read that is not scoped to the authenticating user's
// org resolves against the login-client PAT's own org, which is how a user in
// an org that forces MFA was once judged by another org's policy (#913).
//
// #917 deleted the last unscoped reader (InstanceLoginPolicyForDisplay, used
// only by a login-form hint nothing rendered) and made loginPolicy take a
// required org id. What remains is that the ONLY exported way to obtain a
// loginclient.LoginPolicy is LoginPolicyForOrg, which refuses an empty org id.
// This test makes that a CI fact: by reflection, every *Client method that
// returns a LoginPolicy is listed, and the list must be exactly
// [LoginPolicyForOrg]. A second reader — scoped or not, in any file of the
// package — fails here and must argue its case, which is a stronger control
// than the previous test's name check on sufficiency.go alone.
func TestLoginClientExposesOnlyAnOrgScopedPolicyRead(t *testing.T) {
	policyType := reflect.TypeOf(loginclient.LoginPolicy{})
	clientType := reflect.TypeOf(&loginclient.Client{})
	var readers []string
	for i := range clientType.NumMethod() {
		m := clientType.Method(i)
		for o := range m.Type.NumOut() {
			if m.Type.Out(o) == policyType {
				readers = append(readers, m.Name)
			}
		}
	}
	require.Equal(t, []string{"LoginPolicyForOrg"}, readers,
		"loginclient.Client exposes a login-policy reader other than LoginPolicyForOrg (#913, #917). Every "+
			"policy read must be scoped to the authenticating user's org; an unscoped one resolves against the "+
			"login-client PAT's own org and can judge a user by another org's policy")
}

// TestGormOpenIsOnlyCalledFromTheAllowlist protects a PHI control that is
// otherwise invisible. GORM's logger renders executed SQL with parameter
// values inlined — `INSERT INTO patients VALUES (2,'HQ-OPD-0001427','Suresh
// Kumar')` — on its error and slow-query paths. The only thing keeping that
// out of the logs is logger.Silent in each gorm.Config, and a new pool
// opened anywhere else would default to logger.Warn and start emitting.
// tenantdb.Open cannot defend against a call site it does not own, so the
// defence has to be here.
func TestGormOpenIsOnlyCalledFromTheAllowlist(t *testing.T) {
	root := "../.."
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		// archtest's own source necessarily mentions gorm.Open (this check,
		// its allowlist, its fixtures). Excluding the package avoids the
		// self-match rather than allowlisting it, which would otherwise read
		// as "archtest may open pools".
		if strings.HasPrefix(rel, "internal/archtest/") {
			return nil
		}
		if gormOpenAllowlist[rel] {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		found, err := sourceCallsGormOpen(src)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		if found {
			t.Errorf("%s calls gorm.Open. GORM's logger inlines parameter values into the "+
				"SQL it echoes, so a pool opened without logger.Silent writes patient data "+
				"to the logs on every failing or slow query. Use tenantdb.Open. If you "+
				"genuinely need another pool, bring it to review — don't add this file to "+
				"gormOpenAllowlist in arch_test.go on your own.", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}
