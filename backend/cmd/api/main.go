package main

import (
	"cloud.google.com/go/storage"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/valkey-io/valkey-go"
	"go.temporal.io/sdk/client"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/helivanta/internal/bootstrap"
	"github.com/tesserix/helivanta/internal/config"
	"github.com/tesserix/helivanta/internal/customeronboarding"
	"github.com/tesserix/helivanta/internal/httpserver"
	"github.com/tesserix/helivanta/internal/mediconnectclaims"
	"github.com/tesserix/helivanta/internal/modules/billing"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/iam/loginclient"
	"github.com/tesserix/helivanta/internal/modules/mediconnect"
	mediconnectcontract "github.com/tesserix/helivanta/internal/modules/mediconnect/contract"
	"github.com/tesserix/helivanta/internal/modules/patientmaster"
	"github.com/tesserix/helivanta/internal/modules/payments"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/internal/modules/supply"
	"github.com/tesserix/helivanta/internal/modules/workforce"
	"github.com/tesserix/helivanta/internal/modules/workspace"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/requestid"
	"github.com/tesserix/helivanta/internal/release"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/logging"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/ratelimit"
	"github.com/tesserix/helivanta/pkg/session"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/helivanta/pkg/transit"
	"github.com/tesserix/helivanta/pkg/workloadidentity"
	"k8s.io/client-go/rest"
)

// sessionSigningKeyID is the `kid` Helivanta's session tokens carry until key
// rotation is designed (out of scope here, plan Task 2 / spec D5 — the
// header exists from the start so rotation is not precluded later).
// Fixed rather than derived from the key material itself: deriving it
// from the key would make "kid" a second, redundant fingerprint of the
// exact secret this whole package exists to keep out of logs and error
// messages.
const sessionSigningKeyID = "helivanta-session-v1"

// version and commit are stamped at build time via -ldflags
// "-X main.version=... -X main.commit=..." (see ../../../Dockerfile.api).
// They default to these values for `go run`/`go test`, where no linker
// flags are supplied, so a local dev boot never reports a misleadingly
// specific version.
var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()
	// Before anything else logs: until this runs, slog.Default() is the
	// unconfigured text handler on stderr and nothing is redacted.
	slog.SetDefault(logging.New(cfg.LogLevel))
	slog.Info("starting", "version", version, "commit", commit)
	// Logged once at boot because HELIVANTA_ENV silently gates production safety
	// checks (see Config.IsDev) — a prod process accidentally started with
	// HELIVANTA_ENV=dev would otherwise disable them with no signal anywhere.
	slog.Info("resolved environment", "env", cfg.Env, "is_dev", cfg.IsDev())
	identityClient, err := newOrganizationIdentity(cfg)
	if err != nil {
		return err
	}

	// Resolved before anything else that costs time or a network round
	// trip (DB, NATS, OpenFGA): a missing or malformed signing key is a
	// configuration defect the operator can fix in seconds, and it
	// should be the FIRST thing a bad deploy reports, not something
	// discovered after a DB connection and a set of migrations already
	// ran. See config.SessionSigningKeySeed's doc comment for why this
	// refuses rather than generating or defaulting a key — it is a
	// data/identity control (engineering-principles.md §3) and fails
	// CLOSED, unlike every other cfg.* value read so far.
	//
	// Task 2 only decoded and validated the key here, deliberately not
	// yet turned into a session.Signer/session.Verifier: nothing minted
	// or checked a Helivanta session until Task 4 of
	// docs/superpowers/plans/2026-08-15-zitadel-auth.md landed the login
	// endpoint and the request-path verifier that use it — see the
	// Signer/Verifier construction just below run() builds the OpenFGA
	// client, where both are now actually wired to something.
	sessionSeed, err := cfg.SessionSigningKeySeed()
	if err != nil {
		return err
	}
	// Fail boot before any network call if the WebAuthn RP ID is not the
	// one value this environment allows (see ValidatedWebAuthnRPID).
	webAuthnRPID, err := cfg.ValidatedWebAuthnRPID()
	if err != nil {
		return err
	}
	// Same rung for the server-side OIDC redirect_uri's origin (#915): a
	// missing or wrong HELIVANTA_WEB_ORIGIN outside dev refuses boot.
	webOrigin, err := cfg.ValidatedWebOrigin()
	if err != nil {
		return err
	}
	// Resolved alongside the signing key, for the same reason: a missing
	// login-client PAT is a configuration defect, not a runtime one, and
	// it should surface before anything else costs time or a network
	// round trip. See config.RequireZitadelLoginClientToken's doc
	// comment for why this fails closed rather than booting with login
	// silently broken — the SAME direction SessionSigningKeySeed already
	// takes for a different secret, immediately above.
	zitadelLoginClientToken, err := cfg.RequireZitadelLoginClientToken()
	if err != nil {
		return err
	}
	// zitadelLoginClient speaks Zitadel's v2 login-client API
	// (internal/modules/iam/loginclient), authenticated with the PAT
	// just resolved above. baseURL is cfg.ZitadelIssuerURL — the SAME
	// Zitadel origin zitadelVerifier's OIDC discovery uses below —
	// because loginclient's endpoints live on Zitadel's core API, not a
	// separate host. http.DefaultClient matches every other
	// loginclient.New call site in this codebase;
	// loginclient.defaultTimeout bounds every call it makes, so this
	// does not need its own per-request timeout.
	//
	// Constructed here, well before bootstrap.NewRegistry below, rather
	// than at its original call site beside loginUIHandlers further
	// down: #916's renewal route (iam/renew.go, design spec D3) needs
	// this SAME client threaded into iam.Module.SetUserStateChecker via
	// bootstrap.NewRegistry, and this file must construct exactly one
	// *loginclient.Client, never a second — the same "one instance,
	// shared" rule this file already applies to sessionVerifier,
	// revocationChecker and limiter (see their own comments below).
	zitadelLoginClient := loginclient.New(cfg.ZitadelIssuerURL, zitadelLoginClientToken, http.DefaultClient)
	// Same class of check, same reason to run it here: a non-positive
	// IDLE_TIMEOUT parses cleanly (so getenvDuration's mistyped-value
	// fallback never sees it) and then fails closed at the worst possible
	// granularity — every session minted already past its idle deadline,
	// so every clinician's every request is refused with session_idle.
	// See config.RequireIdleTimeout's doc comment for why a boot refusal
	// is the only place that defect can usefully surface, and why it is
	// deliberately not clamped to the default.
	idleTimeout, err := cfg.RequireIdleTimeout()
	if err != nil {
		return err
	}
	// Same class of check, beside its sibling: a SESSION_TTL below
	// config.MinSessionTTL parses cleanly and then expires every session
	// before the renewal schedule can fire, signing out the whole estate
	// (#921). Refused here, before any network round trip, so the error
	// names SESSION_TTL rather than surfacing later as session.NewSigner's
	// signing-key error. sessionTTL, never cfg.SessionTTL, is what every
	// consumer below reads — see config.RequireSessionTTL's doc comment.
	sessionTTL, err := cfg.RequireSessionTTL()
	if err != nil {
		return err
	}
	// Same class of check, same reason to run it here: an unconfigured
	// trust boundary is a configuration defect, not a runtime one, and it
	// should surface before anything else costs time or a network round
	// trip. See config.RequireTrustedProxyCIDRs' doc comment for why an
	// unset TRUSTED_PROXY_CIDRS outside HELIVANTA_ENV=dev must refuse boot
	// rather than silently run in the coarse, hospital-wide-rate-limit-
	// bucket mode #870's raw-TCP-peer fallback produces.
	if err := cfg.RequireTrustedProxyCIDRs(); err != nil {
		return err
	}
	sessionKey := ed25519.NewKeyFromSeed(sessionSeed)
	// Logging a fingerprint of the PUBLIC key (never the private key,
	// never the seed) confirms the key loaded, the same way "resolved
	// environment" confirms HELIVANTA_ENV without printing a secret. The
	// public key itself is not secret either, but a fingerprint keeps
	// this line short and avoids training anyone to expect a raw key
	// value in a log line.
	sessionKeyFingerprint := sha256.Sum256(sessionKey.Public().(ed25519.PublicKey))
	slog.Info("session signing key loaded",
		"kid", sessionSigningKeyID,
		"issuer", cfg.SessionIssuer,
		// .String(), not the bare time.Duration: slog has no special case
		// for time.Duration, so an unconverted value renders as a raw
		// nanosecond int64 (900000000000 for the 15-minute default) —
		// observed to false-positive-match pkg/logging's 12-digit Aadhaar
		// pattern and come out as "[REDACTED:aadhaar]" instead of a
		// readable TTL. .String() ("15m0s") is unambiguous, readable, and
		// has no digit run long enough to trip any redaction pattern.
		"ttl", sessionTTL.String(),
		"public_key_fingerprint", hex.EncodeToString(sessionKeyFingerprint[:8]),
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	documentsEnabled, err := cfg.RequireDocumentStorage()
	if err != nil {
		return err
	}
	var documents *attachments.GCS
	var workflows client.Client
	if documentsEnabled {
		cloud, err := storage.NewClient(ctx)
		if err != nil {
			return errors.New("private document storage identity unavailable")
		}
		defer func() {
			if err := cloud.Close(); err != nil {
				slog.Error("document storage close unavailable")
			}
		}()
		documents, err = attachments.NewGCS(cloud, cfg.DocumentQuarantineBucket, cfg.DocumentReleasedBucket)
		if err != nil {
			return err
		}
	}
	// Enabled pharmacy evidence without private storage is a misconfiguration, not a quiet 503.
	if cfg.PharmacyEvidenceEnabled && !documentsEnabled {
		return errors.New("pharmacy evidence requires the private document storage and scanner pipeline")
	}
	if cfg.EmergencyWorkflowsEnabled {
		if err := cfg.RequireEmergencyWorkflows(); err != nil {
			return err
		}
	}
	if cfg.PrivacyDeadlinesEnabled {
		if err := cfg.RequirePrivacyDeadlines(); err != nil {
			return err
		}
	}
	if documentsEnabled || cfg.EmergencyWorkflowsEnabled || cfg.PrivacyDeadlinesEnabled {
		startup, cancel := context.WithTimeout(ctx, 15*time.Second)
		workflows, err = client.DialContext(startup, client.Options{HostPort: cfg.TemporalAddress, Namespace: cfg.TemporalNamespace, Logger: slog.Default()})
		cancel()
		if err != nil {
			return errors.New("durable workflow client unavailable")
		}
		defer workflows.Close()
	}

	transitEnabled, err := cfg.RequireTransit()
	if err != nil {
		return err
	}
	var vault *transit.Client
	if transitEnabled {
		vault, err = transit.New(cfg.OpenBaoAddr, cfg.OpenBaoTransitMount, transit.KubernetesLogin(cfg.OpenBaoAuthRole, cfg.OpenBaoTokenPath), nil)
		if err != nil {
			return err
		}
	}

	// OpenWithSystem, not Open: this binary reconciles authorization,
	// drains the outbox and prunes retention, and all three read across
	// every tenant. It refuses to boot if SYSTEM_DATABASE_URL is missing
	// or names a role that cannot bypass RLS — deliberately, because the
	// degraded mode is invisible (#894): those three operations would each
	// return zero rows, change nothing, and log success indefinitely.
	db, err := tenantdb.OpenWithSystem(cfg.AppDatabaseURL, cfg.AdminDatabaseURL, cfg.SystemDatabaseURL)
	if err != nil {
		return err
	}

	// Constructed once, before the registry, and handed to BOTH
	// bootstrap.NewRegistry (which threads it into iam.New) and
	// authn.Middleware below: the module's sign-out/revoke handlers and
	// its broadcast consumer must invalidate the SAME cache instance the
	// authentication path reads on every request. Two separately
	// constructed checkers would compile and pass most tests while the
	// middleware's cache silently never gets invalidated (#781).
	revocationChecker := iam.NewRevocationChecker(db)

	registry, err := bootstrap.NewRegistry(revocationChecker, zitadelLoginClient)
	if err != nil {
		return err
	}

	migs := bootstrap.PlatformMigrations()
	for _, m := range registry.All() {
		migs = append(migs, m.Migrations()...)
	}
	if err := db.Migrate(ctx, migs); err != nil {
		return err
	}
	if bad, err := db.LintRLS(ctx); err != nil {
		return err
	} else if len(bad) > 0 {
		return fmt.Errorf("tables missing forced RLS: %v", bad)
	}

	// Beside LintRLS and for the same reason: a control that only runs
	// when someone remembers to run it is not a control. registry is
	// already built at this point, so the declared set is the real one.
	if bad, err := db.LintDirectedProvenance(ctx, registry.DirectedWriteTables()); err != nil {
		return fmt.Errorf("lint directed provenance: %w", err)
	} else if len(bad) > 0 {
		return fmt.Errorf("directed-write tables cannot carry provenance: %v", bad)
	}

	// The directed allowlist is a constructor argument, not a later
	// call: the map is read by the consumer goroutines the Bus starts,
	// so there is no safe moment to mutate it afterwards and no method
	// that could. It comes from the module declarations the registry
	// already validated; passing nothing would refuse every directed
	// event rather than silently permit one (#932).
	bus, err := events.NewBus(cfg.NATSURL, registry.DirectedSubjects()...)
	if err != nil {
		return err
	}
	defer bus.Close()

	// zitadelVerifier verifies a Zitadel ID token through standard OIDC
	// (plan Task 3). Task 4 narrows where that verifier is used: it is
	// ONLY the login endpoint's job now (see loginHandlers below) to
	// look at a raw Zitadel token at all. Every ordinary /v1 request
	// verifies a Helivanta session instead (requestVerifier, built from
	// sessionVerifier just below) — that is what ends the interim state
	// recorded in the plan's "Interim-state note" after Task 3, where
	// Principal.TenantID could only ever be empty because nothing yet
	// minted a session carrying a real one.
	zitadelVerifier, err := authn.NewZitadelVerifier(ctx, cfg.ZitadelIssuerURL, cfg.ZitadelClientID)
	if err != nil {
		return err
	}

	// sessionSigner mints Helivanta sessions (login, and Task 5's tenant
	// switch); sessionVerifier checks them. Built from the SAME
	// sessionKey decoded and refused-to-boot-without above, and the SAME
	// sessionSigningKeyID logged there — a Signer and Verifier
	// constructed from two different keys or kids would silently refuse
	// every session this process itself mints, which is exactly the kind
	// of self-inflicted outage a single shared source of truth for both
	// avoids.
	sessionSigner, err := session.NewSigner(sessionKey, sessionSigningKeyID, cfg.SessionIssuer, sessionTTL)
	if err != nil {
		return err
	}
	sessionVerifier, err := session.NewVerifier(sessionKey.Public().(ed25519.PublicKey), sessionSigningKeyID, cfg.SessionIssuer)
	if err != nil {
		return err
	}
	// requestVerifier is what bootstrap.V1Chain mounts in front of every
	// ordinary /v1 route (below). It refuses a raw Zitadel ID token
	// outright — see authn.NewSessionVerifier's doc comment for why that
	// is structural (wrong algorithm and wrong issuer), not a check this
	// code has to remember to make.
	requestVerifier := authn.NewSessionVerifier(sessionVerifier)

	fga, err := authz.NewClient(ctx, cfg.OpenFGAURL, cfg.OpenFGAStore)
	if err != nil {
		return err
	}
	if err := platform.Reconcile(ctx, registry, db, fga); err != nil {
		return err
	}
	currentAuthorization, err := iam.NewCurrentAuthorization(db, registry, fga)
	if err != nil {
		return err
	}

	// gin.Recovery() does not route through slog — gin builds its own
	// log.New(gin.DefaultErrorWriter, ...) rather than using log.Default(),
	// so slog.SetDefault's redirection of the standard library's log package
	// never reaches it, and a handler panic writes straight to os.Stderr with
	// whatever identifier triggered it still in the clear. Everything the
	// process emits is screened for PHI, so this is the one place gin's own
	// writer has to be wrapped explicitly to keep that true. PHI, not
	// secrets: the redactor does not detect key material, tokens or passwords
	// (#840, pkg/logging's package doc).
	gin.DefaultErrorWriter = logging.NewRedactingWriter(gin.DefaultErrorWriter)

	// cfg.TrustedProxyCIDRs (#867 Task 4 fix round 3, Finding C1): empty
	// unless TRUSTED_PROXY_CIDRS is set, which httpserver.New treats as
	// "trust no proxy" — see that function's own doc comment for why
	// this must never fall through to gin's trust-everyone default.
	srv := httpserver.New(
		[]httpserver.ReadyCheck{
			{Name: "postgres", Check: db.PingContext},
			{Name: "nats", Check: bus.Ping},
			{Name: "openfga", Check: fga.Ping},
		},
		cfg.TrustedProxyCIDRs,
		requestid.Middleware(),
	)
	// sessionSecureCookie is the SAME value passed to iam.NewLoginHandlers
	// below (!cfg.IsDev()) — a tenant switch re-mints the identical
	// session cookie login mints, so the two must never disagree on
	// `secure`. Computed once, here, so there is exactly one place this
	// could get out of sync rather than two call sites independently
	// negating cfg.IsDev().
	sessionSecureCookie := !cfg.IsDev()
	currentClaims, err := mediconnectclaims.FromEnv(os.Getenv)
	if err != nil {
		return errors.New("invalid MediConnect current claim owner configuration")
	}
	scopedAuthorizer := iam.NewScopedAuthorizer(db, fga)
	sourceChecks, sourceCaller, err := supplierTradeSourceIdentity()
	if err != nil {
		return err
	}
	stockProducts := platform.StockProducts(registry.All(), db)
	deps := platform.Deps{
		SourceChecks:                sourceChecks,
		SourceAdministration:        iam.NewSourceAdministrationGuard(db, fga),
		OperatingAuthorizer:         iam.NewOperatingAuthorizer(db, fga, platform.IndependentStaffIdentities(registry.All(), db), platform.OperatingLocations(registry.All(), db)),
		IndependentStaff:            platform.IndependentStaffIdentities(registry.All(), db),
		GovernanceTopology:          platform.GovernanceTopology(registry.All(), db),
		GovernanceSources:           platform.GovernanceSources(registry.All(), db),
		OperatingLocations:          platform.OperatingLocations(registry.All(), db),
		TradingEndpoints:            platform.TradingEndpoints(registry.All(), db, platform.DepartmentReferences(registry.All(), db)),
		Membership:                  currentAuthorization,
		StaffActors:                 platform.StaffActors(registry.All(), db),
		StaffInvitationTargets:      platform.StaffInvitationTargetReader(registry.All(), db),
		AssignmentTargets:           platform.AssignmentTargets(registry.All(), db),
		PurchaseOrderActors:         platform.PurchaseOrderActors(registry.All(), db),
		StocktakeActors:             platform.StocktakeActors(registry.All(), db),
		WardIndentActors:            platform.WardIndentActors(registry.All(), db),
		StockProducts:               stockProducts,
		OrderProducts:               platform.OrderProducts(registry.All(), db, stockProducts),
		StaffPostingSources:         platform.StaffPostingSources(registry.All(), db),
		PartnerMembers:              platform.PartnerMembers(registry.All(), db),
		DepartmentReferences:        platform.DepartmentReferences(registry.All(), db),
		PharmacyEmployers:           platform.PharmacyEmployers(registry.All(), db),
		SupplierEmployers:           platform.SupplierEmployers(registry.All(), db),
		DepartmentScopes:            platform.DepartmentScopes(registry.All(), db),
		ScopedAuthorizer:            scopedAuthorizer,
		EmploymentActivationEnabled: cfg.EmploymentActivationEnabled,
		ProxyClinicalCaptureEnabled: cfg.ProxyClinicalCaptureEnabled,
		CurrentClaims:               currentClaims,
		EmergencyDispatchEnabled:    cfg.EmergencyDispatchEnabled,
		AllergyRecordingEnabled:     cfg.AllergyRecordingEnabled,
		PharmacyEvidenceEnabled:     cfg.PharmacyEvidenceEnabled,
		EmergencyWorkflowsEnabled:   cfg.EmergencyWorkflowsEnabled,
		PrivacyDeadlinesEnabled:     cfg.PrivacyDeadlinesEnabled,
		OrganizationIdentity:        identityClient.proof,
		StaffAccounts:               identityClient.staff,
		Documents:                   documents,
		Transit:                     vault,
		PaymentsProviderURL:         cfg.RazorpayAPIURL,
		PaymentsWebhookBaseURL:      cfg.PaymentsWebhookBaseURL,
		Workflows:                   workflows,
		DB:                          db,
		Bus:                         bus,
		Authz:                       fga,
		Roles:                       currentAuthorization,
		SessionSigner:               sessionSigner,
		SessionTTL:                  sessionTTL,
		SessionSecureCookie:         sessionSecureCookie,
		Reconcile: func(ctx context.Context, tenantID string) error {
			return platform.ReconcileTenant(ctx, registry, fga, tenantID)
		},
		// IdleTimeout feeds iam's activity route (#848 Task 4) — see
		// platform.Deps' field doc comment. That route's rate budget
		// does NOT travel through Deps: it is registered through
		// platform.Router, so it already passes through
		// ratelimit.Middleware via bootstrap.RateLimitConfig's Tight
		// map, the same mechanism (and the same limiter instance built
		// below) every other authenticated route already uses.
		IdleTimeout: idleTimeout,
	}

	deps.TradingRelationships = supply.NewRelationshipAuthority(db, deps.TradingEndpoints, sourceChecks, deps.OrganizationIdentity)
	deps.FulfilmentOrders = platform.FulfilmentOrders(registry.All(), deps)
	deps.ReceivingAuthority = platform.ReceivingAuthority(registry.All(), deps)
	deps.SupplierShipmentSafety = platform.SupplierShipmentSafety(registry.All(), deps)
	deps.HospitalSourceAuthority = platform.HospitalSourceAuthority(registry.All(), deps)
	deps.SupplierStockCancellation = platform.SupplierStockCancellation(registry.All(), deps)
	deps.PartnerScopes = iam.NewPartnerScopeAuthorizer(deps)
	deps.StaffMFARecovery = platform.StaffMFARecovery(registry.All(), deps)
	deps.StaffLoginInvitations = platform.StaffLoginInvitations(registry.All(), deps)

	if sourceCaller != nil {
		srv.Engine.POST(suppliertrade.SourceCheckPath, supply.NewTradingSourceCheckHandler(deps, sourceCaller))
		srv.Engine.POST(suppliertrade.RelationshipCheckPath, supply.NewRelationshipCheckHandler(deps, sourceCaller))
	}
	if os.Getenv("MEDICONNECT_CLAIM_VERIFICATION_ENABLED") == "true" {
		account := os.Getenv("MEDICONNECT_CLAIM_CALLER")
		if account == "" {
			return errors.New("current claim verification requires an explicit owner workload")
		}
		kubeConfig, err := rest.InClusterConfig()
		if err != nil {
			return errors.New("current claim verification requires Kubernetes identity")
		}
		caller, err := workloadidentity.New(kubeConfig, mediconnectcontract.ClaimWorkloadAudience, account)
		if err != nil {
			return err
		}
		srv.Engine.POST(mediconnectcontract.CurrentClaimPath, mediconnect.NewClaimCheckHandler(deps, caller))
	}

	if os.Getenv("HOSPITAL_PROVISIONING_ENABLED") == "true" {
		kubeConfig, err := rest.InClusterConfig()
		if err != nil {
			return errors.New("hospital provisioning requires Kubernetes identity")
		}
		caller, err := workloadidentity.New(kubeConfig, "helivanta-provisioning", "system:serviceaccount:onboarding:onboarding-api")
		if err != nil {
			return err
		}
		srv.Engine.POST("/internal/v1/hospital-enrolments", iam.NewOnboardingHandler(deps, caller))
		srv.Engine.POST("/internal/v1/customer-workspaces", customeronboarding.NewWorkspaceHandler(caller, iam.NewCustomerWorkspaceAuthority(deps), workforce.NewCustomerWorkspaceInitializer(deps), pharmacy.NewCustomerWorkspaceInitializer(deps)))
	}

	// The chain itself lives in bootstrap.V1Chain, not inline here, so
	// internal/archtest can build its harness from the SAME function that
	// serves production traffic. Inline, the limiter could be deleted from
	// this list and every test would still pass, because the placement
	// test built its own equivalent chain. See V1Chain's comment for the
	// order and why it is load-bearing;
	// internal/archtest.TestThrottledRequestMakesNoOpenFGACall pins it.
	//
	// requestVerifier (a Helivanta session, never a raw Zitadel token) is what
	// gates every route in this group. limiter is constructed once, here,
	// and reused everywhere a rate budget is needed: this chain (through
	// ratelimit.Middleware, which is also where iam's POST
	// /v1/auth/session/activity gets its own Tight-mapped budget — #848
	// Task 4 — with no separate construction) and iam.LoginDeps.Limiter
	// below (#841 — this file must construct exactly one
	// ratelimit.Limiter, never a second).
	var limiter ratelimit.Limiter
	if cfg.ValkeyURL != "" {
		option, err := valkey.ParseURL(cfg.ValkeyURL)
		if err != nil || cfg.ValkeyTimeout <= 0 {
			return errors.New("invalid Valkey limiter configuration")
		}
		option.Dialer.Timeout = cfg.ValkeyTimeout
		shared := ratelimit.NewValkey(option)
		defer shared.Close()
		limiter = shared
		slog.Info("shared rate limiter configured", "backend", "valkey")
	} else {
		limiter = ratelimit.NewMemory(10_000)
	}
	// Filtered list cursors derive their own key from the session seed, so rotating it also retires outstanding cursors.
	cursorSealer, err := pagination.NewSealer(sessionSeed)
	if err != nil {
		return err
	}
	var releasePolicy *release.Service
	if fixture := os.Getenv("HELIVANTA_IDENTITY_FIXTURE"); fixture != "" {
		releasePolicy, err = release.DevelopmentFixture(cfg.Env, cfg.ZitadelIssuerURL, fixture)
	} else {
		releasePolicy, err = release.FromFile(os.Getenv("GROWTHBOOK_API_URL"), os.Getenv("GROWTHBOOK_SDK_KEY_FILE"), os.Getenv("RELEASE_PILOT_POLICY_FILE"))
	}
	if err != nil {
		return err
	}
	deps.ReleasePolicy = releasePolicy
	go releasePolicy.Run(ctx)
	api := platform.NewRouter(
		srv.Engine.Group("/v1", bootstrap.V1Chain(requestVerifier, revocationChecker, limiter, cfg, currentAuthorization,
			iam.NewIdentityGuard(db, bus, revocationChecker, zitadelLoginClient))...),
		currentAuthorization,
	).WithScopedAuthorizer(scopedAuthorizer).WithCursorSealer(cursorSealer).WithReleaseAdmission(releasePolicy.Admission)

	// loginHandlers holds the sign-in decision the server-side OIDC callback
	// runs once it has verified Zitadel's id_token (#915; the browser-era
	// POST /v1/auth/login that also ran it was removed in slice 4). It runs
	// before any Helivanta session exists, outside bootstrap.V1Chain.
	// limiter is the SAME instance V1Chain above uses — #841 reuses it
	// rather than building a second one, keyed under its own "login:"
	// prefix (see login.go) so it cannot bleed into the Principal bucket
	// authenticated routes read from. LoginRateLimitRule is
	// bootstrap-owned for the same reason RateLimitConfig is: one
	// construction path both production and internal/archtest read.
	//
	// Sessions is the SAME sessionVerifier requestVerifier wraps for the
	// /v1 chain, reused rather than built a second time: it is not an
	// authentication gate here (sign-in runs before a session exists) but
	// the renewal-vs-genuine-login discriminator spec D3 turns on — see
	// iam's idleDeadlineFor. A second Verifier built from a different key
	// or kid would silently make every re-sign-in look like a genuine
	// login and re-open the idle window each time, which is exactly the
	// #848 failure that looks like success.
	signupHandlers, err := customeronboarding.New("http://onboarding-api.onboarding.svc.cluster.local:8080", "/var/run/customer-onboarding/token", "https://helivanta.app")
	if err != nil {
		return err
	}
	if enabled := os.Getenv("HELIVANTA_LOCAL_ONBOARDING"); enabled != "" {
		signupHandlers, err = customeronboarding.NewLocalCustomerOwner(cfg.Env, cfg.ZitadelIssuerURL, enabled, os.Getenv("HELIVANTA_IDENTITY_FIXTURE"))
		if err != nil {
			return err
		}
	}
	recoveryOwner := signupHandlers
	if enabled := os.Getenv("HELIVANTA_PASSWORD_RECOVERY_FIXTURE"); enabled != "" {
		fixtureOwner, fixtureErr := customeronboarding.NewLocalPasswordRecoveryOwner(cfg.Env, cfg.ZitadelIssuerURL, enabled, os.Getenv("HELIVANTA_IDENTITY_FIXTURE"))
		if fixtureErr != nil {
			return fixtureErr
		}
		recoveryOwner = fixtureOwner
	}
	loginHandlers := iam.NewLoginHandlers(iam.LoginDeps{
		Zitadel:           zitadelVerifier,
		Roles:             currentAuthorization,
		Signer:            sessionSigner,
		Sessions:          sessionVerifier,
		CurrentIdentity:   zitadelLoginClient,
		RecoveryAdmission: recoveryOwner,
		TTL:               sessionTTL,
		IdleTimeout:       idleTimeout,
		SecureCookie:      sessionSecureCookie,
		Limiter:           limiter,
		Limit:             bootstrap.LoginRateLimitRule(cfg),
	})

	// zitadelLoginClient is constructed once, well above (beside
	// zitadelLoginClientToken), and reused here — see that construction
	// site's comment for why this file must build exactly one
	// *loginclient.Client.
	// loginUIHandlers backs Helivanta's own login form (plan #854 Task 4,
	// #867 Task 4, #948, #856): unauthenticated routes reading an auth
	// request (GET /v1/auth/login/request/:id), checking a password (POST
	// /v1/auth/login/password), checking a native TOTP factor (POST
	// /v1/auth/login/factor), confirming a natively enrolled TOTP
	// (POST /v1/auth/login/enroll), and changing a password that must
	// change (POST /v1/auth/login/password-change). When Helivanta cannot
	// complete a login it refuses it in its own words; nothing hands the
	// browser to Zitadel's hosted UI (#947). db is the SAME *tenantdb.DB every
	// other module in this file shares — LoginUIHandlers uses it only
	// for the login_attempt table (0004_iam), which is not tenant-scoped
	// (see that migration's own comment in iam/module.go). AuthRequest
	// and Password reuse the SAME limiter instance as
	// loginHandlers and V1Chain above (#841's rule: this file must
	// construct exactly one ratelimit.Limiter, never a second) — see
	// NewLoginUIHandlers' own doc comment on why sharing the limiter is
	// still safe: each route keys its bucket under its own prefix
	// (login_auth_request:, login_password:) — distinct
	// from each other AND from both the sign-in decision's "login:"
	// bucket and ratelimit.Middleware's Principal bucket, so none of the
	// six can bleed into another's budget despite sharing one Limiter.
	// The reason the buckets are separate: a shared key would let
	// credential-guessing traffic exhaust the same budget as merely
	// LOADING the login form, so an attacker (or one clinician
	// mistyping their password repeatedly) could lock people out of the
	// sign-in page itself — a self-inflicted denial of service on the
	// sign-in path that buckets are distinct specifically to prevent.
	// AuthRequest/Password/Account/PasswordChange take
	// bootstrap.SignInIPRateLimitRule(cfg), not the sign-in decision's
	// per-subject rule: they are keyed on client IP, which every person
	// behind one hospital address shares (#1278). Factor and Enroll are DIFFERENT and get their OWN Rule,
	// bootstrap.FactorRateLimitRule(cfg) — see that function's doc
	// comment: each is a six-digit code-guessing surface and a PRIMARY
	// brute-force control, not a page-load budget, so folding them into
	// LoginRateLimitRule would size them for the wrong threat. They share
	// the Rule but not the bucket (iam's enrollRateBucket).
	loginUIHandlers := iam.NewLoginUIHandlers(zitadelLoginClient, db,
		limiter, bootstrap.SignInIPRateLimitRule(cfg), bootstrap.FactorRateLimitRule(cfg))
	loginUIHandlers.SetNativeWebClientID(cfg.ZitadelClientID)
	loginUIHandlers.SetWebAuthnRPID(webAuthnRPID)

	// Mounted through bootstrap so the bypass is declared in one
	// enumerable place and pinned by
	// archtest.TestEveryEngineRouteIsDeclaredOrAllowlisted — a route on the
	// raw engine otherwise escapes platform.Router entirely.
	// authRequest/password/factor/enroll are the real loginUIHandlers
	// methods — MountUnauthenticated's nil guard is what makes
	// `go run ./cmd/api` refuse to boot if any of them is ever
	// missing, per its own doc comment.
	bootstrap.MountUnauthenticated(srv.Engine,
		loginUIHandlers.AuthRequest, loginUIHandlers.Password, loginUIHandlers.Account, loginUIHandlers.Factor,
		loginUIHandlers.Enroll, loginUIHandlers.PasswordChange, workspace.PublicHandler(db, limiter), payments.Webhook(deps, limiter))

	zitadelLoginClient.SetTenantUserResolver(signupHandlers)
	zitadelLoginClient.SetTenantTargetResolver(signupHandlers)
	zitadelLoginClient.SetTenantIdentityResolver(signupHandlers)
	if enabled := os.Getenv("HELIVANTA_IDENTITY_FIXTURE"); enabled != "" && os.Getenv("HELIVANTA_LOCAL_ONBOARDING") == "" {
		resolver, fixtureErr := customeronboarding.NewLocalIdentityResolver(cfg.Env, cfg.ZitadelIssuerURL, enabled)
		if fixtureErr != nil {
			return fixtureErr
		}
		zitadelLoginClient.SetTenantUserResolver(resolver)
		zitadelLoginClient.SetTenantTargetResolver(resolver)
		zitadelLoginClient.SetTenantIdentityResolver(resolver)
	}
	bootstrap.MountReleaseAvailability(srv.Engine, releasePolicy.PublicHandler(limiter))
	recoveryHandlers, err := customeronboarding.NewPasswordRecoveryHandlers(recoveryOwner, customeronboarding.PasswordRecoveryDeps{Requests: zitadelLoginClient, ClientID: cfg.ZitadelClientID, Limiter: limiter})
	if err != nil {
		return err
	}
	bootstrap.MountPasswordRecovery(srv.Engine, recoveryHandlers.Start, recoveryHandlers.Status, recoveryHandlers.Verify, recoveryHandlers.Prepare, recoveryHandlers.Cancel, recoveryHandlers.Password, recoveryHandlers.Adopt)
	bootstrap.MountAccountDiscovery(srv.Engine, signupHandlers.DiscoverAccounts, signupHandlers.VerifyAccounts, signupHandlers.AccountChoices)
	bootstrap.MountLoginResume(srv.Engine, loginUIHandlers.Resume)
	signupHandlers.SetSessionParker(loginUIHandlers)
	// #1948 D4: a completed invitation is admitted before the session is parked.
	signupHandlers.SetInvitationAdmitter(deps.StaffLoginInvitations)
	// #915 spec D1: the server-side OIDC start and callback. The callback
	// runs loginHandlers' own decision and, for a signup, the same
	// continuation POST /v1/auth/signup/sign-in runs; both share the one
	// limiter, each route under its own per-IP bucket.
	oidcEndpoint, err := authn.DiscoverEndpoint(ctx, cfg.ZitadelIssuerURL)
	if err != nil {
		return err
	}
	signupSigninDeps := customeronboarding.SigninDeps{Tokens: zitadelVerifier, Revocations: revocationChecker, Limiter: limiter, Limit: bootstrap.LoginRateLimitRule(cfg)}
	oidcHandshake, err := iam.NewOIDCHandshakeHandlers(iam.OIDCHandshakeDeps{
		Login:       loginHandlers,
		SigningSeed: sessionSeed,
		ClientID:    cfg.ZitadelClientID,
		Endpoint:    oidcEndpoint,
		WebOrigin:   webOrigin,
		Signup:      signupHandlers.ContinueSignedIn(signupSigninDeps),
		DB:          db,
		Limiter:     limiter,
		// Start and callback are keyed on client IP before anyone is
		// verified, so they take the building-sized sign-in budget (#1278),
		// not the per-subject login rule: everyone behind one hospital
		// address shares these buckets. The per-subject "login:" budget
		// still applies inside issueSession once Zitadel has verified who
		// it is.
		Limit: bootstrap.SignInIPRateLimitRule(cfg),
	})
	if err != nil {
		return err
	}
	bootstrap.MountOIDCHandshake(srv.Engine, oidcHandshake.Start, oidcHandshake.Callback)
	bootstrap.MountStaffSetup(srv.Engine, signupHandlers.StaffSetup(customeronboarding.StaffSetupDeps{Limiter: limiter, Limit: ratelimit.Rule{Rate: 20, Burst: 10, Per: time.Minute}}))
	bootstrap.MountCustomerSignup(srv.Engine, releasePolicy.Admission("POST", "/v1/auth/signup"), signupHandlers.Start, signupHandlers.Status, signupHandlers.VerifyEmail, signupHandlers.Password, signupHandlers.EmailLink, signupHandlers.PasswordLink, signupHandlers.Signin(signupSigninDeps), signupHandlers.NewReceipt)

	for _, m := range registry.All() {
		if owner, ok := m.(*iam.Module); ok {
			owner.SetOwnerSecurityClient(customeronboarding.NewSecurityClient())
		}
		m.Routes(api, deps)
		if err := bus.StartConsumers(ctx, db, m.Consumers(deps)); err != nil {
			return err
		}
		if err := bus.StartBroadcasts(ctx, m.Broadcasts(deps)); err != nil {
			return err
		}
	}
	if err := releasePolicy.ValidateCompleteRoutes(srv.Engine.Routes()); err != nil {
		return err
	}
	go bus.RunDispatcher(ctx, db)
	// #1386 C-4a: converges payment intents whose webhook never arrived.
	go payments.RunReconciler(ctx, deps)
	// #1416: re-send affiliation steps the other side has not confirmed;
	// the bus dead-letters after five failures and nothing replays them.
	go pharmacy.RunAffiliationRedelivery(ctx, deps)
	// #1637: announces each hospital name version once for the pharmacy counter pickers.
	go workforce.RunHospitalNameAnnouncer(ctx, deps)
	go patientmaster.RunPharmacyAffiliationRedelivery(ctx, deps)
	// #197: counts each midnight a patient spends in a bed, and applies new
	// bed-charging setup to the stays it affects.
	go billing.RunBedCensus(ctx, deps)
	// A separate loop and ticker from the dispatcher's 500ms tick (#835
	// Task 2, spec D3): pruning belongs on its own hourly cadence, not
	// coupled to publish throughput.
	go bus.RunPruner(ctx, db)
	// #869: expired login_attempt rows — each holding a Zitadel session
	// token — are deleted at boot and every loginAttemptTTL, rather than only
	// when the same auth_request_id happens to be read again.
	go loginUIHandlers.RunAttemptSweeper(ctx)
	// #855: records the owner outcome of an unlock whose answer was lost.
	go iam.RunStaffAccountUnlockReconciler(ctx, deps)
	// #1948: settles uncertain invitation answers and retries admission.
	if deps.StaffLoginInvitations != nil {
		go deps.StaffLoginInvitations.RunReconciler(ctx)
	}

	httpSrv := &http.Server{Addr: ":" + cfg.Port, Handler: srv.Engine, ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- httpSrv.ListenAndServe() }()
	slog.Info("api listening", "port", cfg.Port)

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
