package testutil

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"go.temporal.io/sdk/client"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/bootstrap"
	"github.com/tesserix/helivanta/internal/mediconnectclaims"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/requestid"
	"github.com/tesserix/helivanta/internal/release"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/organizationidentity"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/session"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/helivanta/pkg/transit"
)

const (
	TenantA = "11111111-1111-1111-1111-111111111111"
	TenantB = "22222222-2222-2222-2222-222222222222"
)

// StaticVerifier maps bearer tokens to tenant ids for tests.
type StaticVerifier map[string]string

type harnessVerifier map[string]authn.Principal

func (v harnessVerifier) Verify(_ context.Context, raw string) (authn.Principal, error) {
	if p, ok := v[raw]; ok {
		return p, nil
	}
	return authn.Principal{}, context.DeadlineExceeded
}

func newHarnessVerifier(tokens map[string]string) harnessVerifier {
	issuedAt := time.Now()
	claims := make(harnessVerifier, len(tokens))
	for token, tenant := range tokens {
		claims[token] = authn.Principal{
			Subject: "user-" + token, TenantID: tenant,
			AuthTime: issuedAt, IdleDeadline: issuedAt.Add(time.Hour),
		}
	}
	return claims
}

func (s StaticVerifier) Verify(ctx context.Context, raw string) (authn.Principal, error) {
	if tenant, ok := s[raw]; ok {
		// AuthTime is "now", as a real, freshly-issued token's would be.
		// Zero would silently compare as before any non-zero watermark a
		// test configures via HarnessOptions.Revocation, which would make
		// every such caller look already-revoked regardless of intent.
		//
		// IdleDeadline is an hour out for the same shape of reason
		// (#848): authn.Middleware refuses a zero deadline exactly like
		// an already-past one, so leaving it unset would 401 every
		// harness request regardless of what the test is about. An hour
		// is comfortably beyond any harness test's own runtime, so the
		// idle gate never fires incidentally; a test that actually cares
		// about the idle deadline supplies its own Verifier (see
		// HarnessOptions.Verifier and me_test.go's idleDeadlineVerifier).
		return authn.Principal{
			Subject:      "user-" + raw,
			TenantID:     tenant,
			AuthTime:     time.Now(),
			IdleDeadline: time.Now().Add(time.Hour),
		}, nil
	}
	return authn.Principal{}, context.DeadlineExceeded
}

// harnessResolver resolves from a static token→permissions map, so module
// tests need no OpenFGA container. Tests that exercise real tuple
// resolution supply HarnessOptions.Resolver.
type harnessResolver struct {
	tokens map[string]string
	perms  map[string][]authz.Permission
}

func (h harnessResolver) Resolve(_ context.Context, subject, _ string) (authz.PermissionSet, error) {
	return authz.NewPermissionSet(h.perms[strings.TrimPrefix(subject, "user-")]...), nil
}

// noopWriter discards tuple writes for modules that don't mutate
// authorization state, so a harness caller that doesn't set Writer needs
// no TupleWriter of its own.
type noopWriter struct{}

func (noopWriter) GrantRole(context.Context, string, string, authz.Role) error  { return nil }
func (noopWriter) RevokeRole(context.Context, string, string, authz.Role) error { return nil }
func (noopWriter) GrantPermission(context.Context, string, authz.Permission, authz.Role) error {
	return nil
}
func (noopWriter) GrantTenantRole(context.Context, string, authz.Role) error { return nil }

// noopRoleLister returns no bindings for modules that don't need to
// resolve cross-tenant membership, so a harness caller that doesn't set
// Roles needs no RoleLister of its own.
type noopRoleLister struct{}

func (noopRoleLister) ListRoles(context.Context, string) ([]authz.RoleBinding, error) {
	return nil, nil
}

// TestSessionKID/TestSessionIssuer/TestSessionTTL are fixed, obviously-fake
// values for NewSessionSignerForTest, mirroring login_test.go's
// loginTestKID/loginTestIssuer/loginTestTTL constants — kept here too so a
// module test that needs a working re-mint (the tenant-switch route) does
// not have to duplicate them.
const (
	TestSessionKID    = "hms-session-test"
	TestSessionIssuer = "https://hms.test"
	TestSessionTTL    = 15 * time.Minute
)

// NewSessionSignerForTest builds a real Ed25519 Signer/Verifier pair for
// tests that need a WORKING Helivanta session re-mint — the tenant-switch route
// (internal/modules/iam/me.go), specifically. It is deliberately not
// wired into NewHarness's defaults the way Writer/Roles/Membership are:
// HarnessOptions.SessionSigner left nil is exactly the deployment mistake
// (a half-wired entrypoint, or a test that never opted in) the switch
// route must refuse rather than silently issue nothing and claim success
// — see TestSwitchTenantFailsClosedWithoutASigner in
// internal/modules/iam/me_test.go. A caller that wants a working re-mint
// calls this explicitly and sets HarnessOptions.SessionSigner /
// SessionTTL from the result.
func NewSessionSignerForTest(t *testing.T) (*session.Signer, *session.Verifier) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	signer, err := session.NewSigner(priv, TestSessionKID, TestSessionIssuer, TestSessionTTL)
	require.NoError(t, err)
	verifier, err := session.NewVerifier(pub, TestSessionKID, TestSessionIssuer)
	require.NoError(t, err)
	return signer, verifier
}

// alwaysMember is the harness's default MembershipChecker: every subject
// is a member of every tenant, in every tenant, unconditionally. This is
// what keeps HarnessOptions{}'s zero value usable — a test that has not
// opted into membership semantics (the overwhelming majority of module
// tests) should keep exercising the route it is actually about, not trip
// over an incidental 403 from a gate unrelated to what it tests.
type alwaysMember struct{}

func (alwaysMember) IsMember(context.Context, string, string) (bool, error) { return true, nil }

// neverRevoked is the harness's default RevocationChecker: every subject
// answers the zero watermark, unconditionally. This keeps
// HarnessOptions{}'s zero value usable — a test that has not opted into
// revocation semantics (the overwhelming majority of module tests)
// should keep exercising the route it is actually about, not trip over
// an incidental 401 from a gate unrelated to what it tests.
type neverRevoked struct{}

func (neverRevoked) RevokedAfter(context.Context, string) (time.Time, error) {
	return time.Time{}, nil
}

// HarnessOptions are the substitutable dependencies of a module harness.
//
// The zero value is valid: every dependency field falls back to a stub
// -- Writer to noopWriter, Roles to noopRoleLister, Membership to
// alwaysMember -- so a caller that only cares about, say, tenant
// isolation on a CRUD route can build a harness with just Tokens and
// Perms set and get sensible, permissive defaults everywhere else.
//
// SessionSigner is the one deliberate exception: it is NOT defaulted to
// a working signer. Left nil, deps.SessionSigner reaches the switch
// route nil on purpose, proving the "no session signer configured"
// failure path (see TestSwitchTenantFailsClosedWithoutASigner in
// internal/modules/iam). Auto-defaulting it here would make that case
// inexpressible again — a caller that wants a working re-mint sets
// SessionSigner/SessionTTL explicitly, typically from
// NewSessionSignerForTest.
type HarnessOptions struct {
	ReleasePolicy               *release.Service
	ReleaseAdmission            func(string, string) gin.HandlerFunc
	StaffAccounts               *staffclient.Client
	EmploymentActivationEnabled bool
	ProxyClinicalCaptureEnabled bool
	PrivacyDeadlinesEnabled     bool
	Workflows                   client.Client
	ProductionOwner             bool
	EmergencyDispatchEnabled    bool
	AllergyRecordingEnabled     bool
	PharmacyEvidenceEnabled     bool
	OrganizationIdentity        *organizationidentity.Client
	Documents                   *attachments.GCS
	Transit                     *transit.Client
	PaymentsProviderURL         string
	CurrentClaims               *mediconnectclaims.Client
	Tokens                      map[string]string
	Perms                       map[string][]authz.Permission
	Writer                      platform.TupleWriter
	Roles                       platform.RoleLister
	Membership                  authz.MembershipChecker
	GovernanceSources           func(*tenantdb.DB) authz.CurrentGovernanceSourceGuard
	ScopedAuthorizer            func(*tenantdb.DB) authz.ScopedAuthorizer
	OperatingAuthorizer         func(*tenantdb.DB) authz.OperatingScopeAuthorizer
	SourceAdministration        func(*tenantdb.DB) authz.SourceAdministrationGuard
	SourceChecks                func(platform.Deps) suppliertrade.SourceChecker
	TradingRelationships        func(platform.Deps) suppliertrade.CurrentRelationshipGuard
	PartnerScopes               func(platform.Deps) authz.PartnerScopeAuthorizer
	Resolver                    authz.Resolver
	// Revocation defaults to a checker that answers "never revoked" for
	// every subject — see neverRevoked's doc comment. Set it explicitly
	// to exercise the credential-revocation gate in authn.Middleware
	// (#781).
	Revocation authn.RevocationChecker
	// Verifier defaults to immutable token claims issued at harness creation.
	// Supply a verifier explicitly to control authentication time or expiry.
	Verifier      authn.TokenVerifier
	SessionSigner *session.Signer
	// SessionTTL must be set alongside SessionSigner — it is the cookie
	// lifetime deps.SessionTTL carries into the switch route, exactly
	// like cfg.SessionTTL in cmd/api. Left at zero when SessionSigner is
	// nil, which is fine: nothing reads it before the signer-nil check.
	SessionTTL          time.Duration
	SessionSecureCookie bool
	// IdleTimeout feeds deps.IdleTimeout (#848 Task 4): the window
	// iam's POST /v1/auth/session/activity re-opens on every call.
	// Defaults to TestSessionTTL (15m) when left zero — comfortably
	// longer than any harness test's own runtime, mirroring
	// the default verifier's hour-out IdleDeadline — so a test that
	// isn't about the activity endpoint's specific window length still
	// gets a sensible, non-zero value rather than a Signer.Mint refusal
	// (idle_deadline <= epoch) if it happens to exercise that route
	// incidentally.
	IdleTimeout time.Duration
	Modules     []platform.Module
}

// NewHarness boots the full module stack (Postgres, NATS, routes,
// consumers, dispatcher) for opts.Modules. One call replaces the four
// near-identical ModuleHarness* constructors this harness used to
// export, collapsed here because Task 3 (#781) added Membership as a
// fifth substitutable dependency and a sixth is coming — four
// near-identical variants was already one too many, and a fifth or
// sixth would only make that worse.
// CursorSealer is an ephemeral filtered-list cursor key for routers a test builds itself.
func CursorSealer(t testing.TB) *pagination.Sealer {
	t.Helper()
	sealer, err := pagination.NewSealer([]byte(rand.Text() + rand.Text()))
	require.NoError(t, err)
	return sealer
}

// migrationKey hashes the whole list, so only byte-identical migrations share a template (#1620).
func migrationKey(migs []tenantdb.Migration) (string, error) {
	raw, err := json.Marshal(migs)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func migrateTemplate(migs []tenantdb.Migration) testinfra.TemplateBuild {
	return func(app, admin, system string) (err error) {
		db, err := tenantdb.OpenWithSystem(app, admin, system)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, db.Close()) }()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err = db.Migrate(ctx, migs); err != nil {
			return err
		}
		// LintRLS reads only the catalog, which every clone copies from this closed template.
		bad, err := db.LintRLS(ctx)
		if err != nil {
			return err
		}
		if len(bad) > 0 {
			return fmt.Errorf("tenant tables must carry forced RLS: %s", strings.Join(bad, "; "))
		}
		return nil
	}
}

// verifyCloneLedger fails closed: a clone whose ledger differs from its migrations came from the wrong template.
func verifyCloneLedger(ctx context.Context, db *tenantdb.DB, migs []tenantdb.Migration) error {
	var applied []string
	if err := db.WithSystem(ctx, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT id FROM schema_migrations`).Scan(&applied).Error
	}); err != nil {
		return err
	}
	pending := make(map[string]bool, len(migs))
	for _, m := range migs {
		pending[m.ID] = true
	}
	unexpected := []string{}
	for _, id := range applied {
		if !pending[id] {
			unexpected = append(unexpected, id)
		}
		delete(pending, id)
	}
	missing := slices.Sorted(maps.Keys(pending))
	slices.Sort(unexpected)
	if len(missing) > 0 || len(unexpected) > 0 {
		return fmt.Errorf("clone ledger differs from its migrations: missing %v, unexpected %v", missing, unexpected)
	}
	return nil
}

func NewHarness(t *testing.T, opts HarnessOptions) (*gin.Engine, *tenantdb.DB, *events.Bus, context.Context) {
	t.Helper()

	writer := opts.Writer
	if writer == nil {
		writer = noopWriter{}
	}
	roles := opts.Roles
	if roles == nil {
		roles = noopRoleLister{}
	}
	membership := opts.Membership
	if membership == nil {
		membership = alwaysMember{}
	}
	revocation := opts.Revocation
	if revocation == nil {
		revocation = neverRevoked{}
	}
	verifier := opts.Verifier
	if verifier == nil {
		verifier = newHarnessVerifier(opts.Tokens)
	}
	idleTimeout := opts.IdleTimeout
	if idleTimeout == 0 {
		idleTimeout = TestSessionTTL
	}

	migs := bootstrap.PlatformMigrations()
	for _, m := range opts.Modules {
		migs = append(migs, m.Migrations()...)
	}
	key, err := migrationKey(migs)
	require.NoError(t, err)
	owner := testinfra.HarnessOwner
	if opts.ProductionOwner {
		owner = testinfra.ProductionOwner
	}
	appDSN, adminDSN, systemDSN := testinfra.StartMigratedPostgres(t, owner, key, migrateTemplate(migs))
	db, err := tenantdb.OpenWithSystem(appDSN, adminDSN, systemDSN)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)

	// The template already ran Migrate and LintRLS, the first of main.go's two boot-time controls (#932).
	require.NoError(t, verifyCloneLedger(ctx, db, migs))

	// The second control is per clone: its table list comes from the
	// modules under test, which the template key does not cover. A
	// module declaring a directed-write table whose provenance columns
	// are nullable fails in its own package's tests instead of only at
	// production boot.
	var directedSubjects, directedTables []string
	for _, m := range opts.Modules {
		directedSubjects = append(directedSubjects, m.DirectedSubjects()...)
		directedTables = append(directedTables, m.DirectedWriteTables()...)
	}
	directedBad, err := db.LintDirectedProvenance(ctx, directedTables)
	require.NoError(t, err)
	require.Empty(t, directedBad, "directed-write tables must carry NOT NULL provenance")

	// Every test shares one NATS server, so each takes its own subject
	// namespace — otherwise one test's consumers would receive another's
	// events. The namespace is testinfra.IsolationKey(t), not t.Name(): a
	// name repeats across `go test -count=N` iterations, which share this
	// server, so iteration 2 would receive iteration 1's events (#929).
	//
	// The directed allowlist is a constructor argument (there is no
	// setter — see events.NewBusInNamespace), so it has to be built
	// before the bus exists, exactly as main.go does it.
	bus, err := events.NewBusInNamespace(testinfra.StartNATS(t), testinfra.IsolationKey(t), directedSubjects...)
	require.NoError(t, err)
	t.Cleanup(bus.Close)

	var scopedAuthorizer authz.ScopedAuthorizer
	if opts.ScopedAuthorizer != nil {
		scopedAuthorizer = opts.ScopedAuthorizer(db)
	}
	var sourceAdministration authz.SourceAdministrationGuard
	if opts.SourceAdministration != nil {
		sourceAdministration = opts.SourceAdministration(db)
	}
	var operatingAuthorizer authz.OperatingScopeAuthorizer
	if opts.OperatingAuthorizer != nil {
		operatingAuthorizer = opts.OperatingAuthorizer(db)
	}
	governanceSources := platform.GovernanceSources(opts.Modules, db)
	if opts.GovernanceSources != nil {
		governanceSources = opts.GovernanceSources(db)
	}
	stockProducts := platform.StockProducts(opts.Modules, db)
	releasePolicy := opts.ReleasePolicy
	if releasePolicy == nil {
		var err error
		releasePolicy, err = release.DevelopmentFixture("dev", "http://auth.tesserix.localhost:20080", "true")
		require.NoError(t, err)
		require.NoError(t, releasePolicy.Refresh(t.Context()))
		go releasePolicy.Run(t.Context())
	}
	deps := platform.Deps{
		ReleasePolicy:               releasePolicy,
		StaffAccounts:               opts.StaffAccounts,
		SourceAdministration:        sourceAdministration,
		OperatingAuthorizer:         operatingAuthorizer,
		IndependentStaff:            platform.IndependentStaffIdentities(opts.Modules, db),
		GovernanceTopology:          platform.GovernanceTopology(opts.Modules, db),
		GovernanceSources:           governanceSources,
		OperatingLocations:          platform.OperatingLocations(opts.Modules, db),
		TradingEndpoints:            platform.TradingEndpoints(opts.Modules, db, platform.DepartmentReferences(opts.Modules, db)),
		Membership:                  membership,
		StaffActors:                 platform.StaffActors(opts.Modules, db),
		StaffInvitationTargets:      platform.StaffInvitationTargetReader(opts.Modules, db),
		AssignmentTargets:           platform.AssignmentTargets(opts.Modules, db),
		PurchaseOrderActors:         platform.PurchaseOrderActors(opts.Modules, db),
		StocktakeActors:             platform.StocktakeActors(opts.Modules, db),
		WardIndentActors:            platform.WardIndentActors(opts.Modules, db),
		StockProducts:               stockProducts,
		OrderProducts:               platform.OrderProducts(opts.Modules, db, stockProducts),
		StaffPostingSources:         platform.StaffPostingSources(opts.Modules, db),
		PartnerMembers:              platform.PartnerMembers(opts.Modules, db),
		DepartmentReferences:        platform.DepartmentReferences(opts.Modules, db),
		PharmacyEmployers:           platform.PharmacyEmployers(opts.Modules, db),
		SupplierEmployers:           platform.SupplierEmployers(opts.Modules, db),
		DepartmentScopes:            platform.DepartmentScopes(opts.Modules, db),
		ScopedAuthorizer:            scopedAuthorizer,
		EmploymentActivationEnabled: opts.EmploymentActivationEnabled,
		ProxyClinicalCaptureEnabled: opts.ProxyClinicalCaptureEnabled,
		PrivacyDeadlinesEnabled:     opts.PrivacyDeadlinesEnabled,
		Workflows:                   opts.Workflows,
		EmergencyDispatchEnabled:    opts.EmergencyDispatchEnabled,
		AllergyRecordingEnabled:     opts.AllergyRecordingEnabled,
		PharmacyEvidenceEnabled:     opts.PharmacyEvidenceEnabled,
		OrganizationIdentity:        opts.OrganizationIdentity,
		Documents:                   opts.Documents,
		Transit:                     opts.Transit,
		PaymentsProviderURL:         opts.PaymentsProviderURL,
		CurrentClaims:               opts.CurrentClaims,
		DB:                          db, Bus: bus, Authz: writer, Roles: roles,
		SessionSigner:       opts.SessionSigner,
		SessionTTL:          opts.SessionTTL,
		SessionSecureCookie: opts.SessionSecureCookie,
		IdleTimeout:         idleTimeout,
	}
	if opts.SourceChecks != nil {
		deps.SourceChecks = opts.SourceChecks(deps)
	}
	if opts.TradingRelationships != nil {
		deps.TradingRelationships = opts.TradingRelationships(deps)
	}
	if opts.PartnerScopes != nil {
		deps.PartnerScopes = opts.PartnerScopes(deps)
	}
	deps.FulfilmentOrders = platform.FulfilmentOrders(opts.Modules, deps)
	deps.ReceivingAuthority = platform.ReceivingAuthority(opts.Modules, deps)
	deps.SupplierShipmentSafety = platform.SupplierShipmentSafety(opts.Modules, deps)
	deps.HospitalSourceAuthority = platform.HospitalSourceAuthority(opts.Modules, deps)
	deps.SupplierStockCancellation = platform.SupplierStockCancellation(opts.Modules, deps)
	deps.StaffMFARecovery = platform.StaffMFARecovery(opts.Modules, deps)
	deps.StaffLoginInvitations = platform.StaffLoginInvitations(opts.Modules, deps)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	// Same middleware chain, same order, as cmd/api/main.go: requestid.Middleware()
	// at the engine level, then authn (which now also checks the credential
	// revocation watermark against Principal.AuthTime — Task 4, #781), then
	// requestid.PrincipalMiddleware() (which needs authn's principal already
	// set), then authz. Then, inside platform.Router itself
	// (internal/platform/router.go), authz.RequireMembership runs before
	// authz.Require on every route not marked authz.NoTenantMembership — the
	// membership gate that closes #781. Without this middleware order, module
	// integration tests exercise requestid.Logger(c) falling back to a bare
	// slog.Default() instead of the request-scoped logger every real request gets,
	// and nothing in the suite catches PrincipalMiddleware being dropped from
	// cmd/api, the membership gate being dropped from platform.Router, or the
	// revocation gate being dropped from authn.Middleware. See
	// TestRequestScopedLoggerCarriesCorrelationFields and
	// internal/modules/reference's membership tests below.
	r.Use(requestid.Middleware())
	resolver := opts.Resolver
	if resolver == nil {
		resolver = harnessResolver{tokens: opts.Tokens, perms: opts.Perms}
	}
	api := platform.NewRouter(r.Group("/v1",
		authn.Middleware(verifier, revocation),
		requestid.PrincipalMiddleware(),
		authz.Middleware(resolver)),
		membership).WithScopedAuthorizer(scopedAuthorizer).WithCursorSealer(CursorSealer(t))
	if opts.ReleaseAdmission != nil {
		api.WithReleaseAdmission(opts.ReleaseAdmission)
	}
	// Consumers and the dispatcher live as long as the test, not as long as
	// ctx: ctx's 90s bound would stop them silently mid-test, and every
	// later wait on an event would time out instead of failing here (#1517).
	workers := t.Context()
	for _, m := range opts.Modules {
		m.Routes(api, deps)
		require.NoError(t, bus.StartConsumers(workers, db, m.Consumers(deps)))
		require.NoError(t, bus.StartBroadcasts(workers, m.Broadcasts(deps)))
	}
	go bus.RunDispatcher(workers, db)
	// Caller cleanups may still use the fixture after t.Context is canceled.
	lifetime := context.WithoutCancel(t.Context())
	var finish context.CancelFunc
	if deadline, bounded := t.Context().Deadline(); bounded {
		lifetime, finish = context.WithDeadline(lifetime, deadline)
	} else {
		lifetime, finish = context.WithCancel(lifetime)
	}
	t.Cleanup(finish)
	return r, db, bus, lifetime
}

// Do issues an authenticated JSON request against the harness router.
func Do(r *gin.Engine, method, path, token, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}
