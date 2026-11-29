package bootstrap

import (
	"github.com/gin-gonic/gin"
)

// UnauthenticatedRoutes is every route deliberately mounted OUTSIDE the
// authenticated /v1 chain, keyed "METHOD /path", with the reason it is
// outside.
//
// This list exists because `srv.Engine.POST(...)` is a hole in the
// repository's strongest routing control. `platform.Router` makes an
// undeclared route inexpressible — every route through it must name a
// permission, and gets membership, rate limiting and authorization for
// free. A route registered directly on the *gin.Engine* gets none of
// that, declares nothing, and appears in no `Declared()` list. Nothing
// distinguished a deliberate bypass from an accidental one until this
// list, and TestEveryEngineRouteIsDeclaredOrAllowlisted, existed.
//
// The bar for an entry is high: a route here is reachable by anyone on
// the network, with no principal, no tenant and no permission check. It
// must be a route that *cannot* work any other way.
// #nosec G101 -- These are public route paths and rationales, never credentials.
var UnauthenticatedRoutes = map[string]string{
	"POST /v1/auth/password-recovery":          "same-origin rate-limited mailbox delivery bound to a validated native tenant request; no account lookup",
	"GET /v1/auth/password-recovery":           "browser-bound retained recovery status; no session or native write",
	"POST /v1/auth/password-recovery/verify":   "one-use dedicated mailbox proof before credential recovery; no session",
	"POST /v1/auth/password-recovery/password": "verified browser-bound retained native reset command; ordinary password/MFA sign-in remains required",

	"POST /v1/auth/password-recovery/prepare": "verified browser-bound no-password preparation and retained receipt; no session or credential change",
	"POST /v1/auth/password-recovery/cancel":  "verified browser-bound cancellation of prepared intent only; processing commands remain fenced",

	"GET /v1/auth/release-capabilities":  "bounded global onboarding availability; no tenant, account or targeting rules",
	"POST /v1/auth/staff-setup/:action":  "same-origin, rate-limited opaque Staff invitation and native proof; grants no business access",
	"POST /v1/auth/accounts":             "same-origin mailbox proof before private separate-account discovery",
	"POST /v1/auth/accounts/verify":      "browser-bound one-use mailbox proof; no application access",
	"GET /v1/auth/accounts":              "bounded display-only choices after mailbox proof, no session required",
	"POST /v1/auth/signup/sign-in":       "receipt-bound continuation using a fresh native ID token and current revocation check before tenant membership exists",
	"GET /v1/auth/signup":                "receipt-bound setup progress before a tenant session exists",
	"POST /v1/auth/signup":               "new owner intent before a tenant exists; same-origin receipt and private workload handoff",
	"POST /v1/auth/signup/new":           "same-origin browser receipt rotation only; no tenant, user or pending intent changes",
	"POST /v1/auth/signup/verify-email":  "native email proof before sign-in; shared proof budget and receipt rotation",
	"POST /v1/auth/signup/password":      "native reset code for the immutable signup owner before sign-in",
	"POST /v1/auth/signup/email-link":    "bounded native verification delivery without identity disclosure",
	"POST /v1/auth/signup/password-link": "bounded native password setup and recovery without identity disclosure",
	"GET /v1/auth/branding/:tenant":      "published display-only branding must render before login; no identity or data access",
	// #1386 C-4a: Razorpay holds no Helivanta session. The account's webhook
	// secret (HMAC over the raw body) is the credential, and a verified
	// delivery only triggers a provider API read; it settles nothing itself.
	"POST /v1/payments/webhooks/razorpay/:tenant/:account": "provider callback authenticated by its HMAC signature, not a session",
	// Creates the Helivanta session, so it cannot require one: it verifies a
	// caller-presented Zitadel ID token, not the Helivanta session the /v1
	// chain checks (#838, spec D1).
	"POST /v1/auth/login": "creates the Helivanta session and therefore cannot require one",

	// #854 Task 4: Helivanta's own login form drives these directly
	// against Zitadel's login-client API, all before any Helivanta session
	// exists — the same reason POST /v1/auth/login above is here.
	"GET /v1/auth/login/request/:id": "renders the login form before any Helivanta session exists",
	"POST /v1/auth/login/password":   "checks the credential that creates the session, so it cannot require one",
	// #1751 spec D3: picks one of the accounts whose password Password just
	// verified. Still no Helivanta session; the parked choice is the proof.
	"POST /v1/auth/login/account": "continues a password already verified for several accounts with the one the person picked",

	// #867 Task 4: the native-MFA factor check. Reached only after
	// Password answers factor_required — there is still no Helivanta
	// session at this point, only a server-held Zitadel session the
	// browser never sees (spec D2) — so it cannot require one either,
	// same as its siblings above. (A fourth route, a hosted-login handoff,
	// was deleted by #947: Helivanta never sends a user to Zitadel's UI.)
	"POST /v1/auth/login/factor": "checks the second factor that creates the session, so it cannot require one",

	// #948: native TOTP enrolment. Reached only after Password answers
	// enrollment_required (forceMfa, nothing enrolled) — again no
	// Helivanta session yet, only the server-held Zitadel session — and
	// it confirms the factor that then creates the session.
	"POST /v1/auth/login/enroll": "confirms the newly enrolled second factor that creates the session, so it cannot require one",

	// #856: a password that must change is changed here, after every factor
	// is proven but still before any Helivanta session exists — the same
	// server-held Zitadel session as the factor step, at its own stage.
	"POST /v1/auth/login/password-change": "completes a sign-in whose password must change first, so it cannot require a session",

	// #1778: continues a sign-in with the session a password-setup step
	// parked server-side, bound to an HttpOnly cookie; it finishes only
	// through the same sufficiency decision as the password step.
	"POST /v1/auth/login/resume": "continues a sign-in right after password setup, so it cannot require a session",
	// #915 spec D1: the server-side OIDC handshake. Start runs before any
	// identity is known and only sets a sealed, path-scoped cookie and
	// redirects to Zitadel; the callback creates the Helivanta session the
	// same way POST /v1/auth/login does, so neither can require one.
	"GET /v1/auth/oidc/start":    "starts a sign-in before any session exists; seals its own state and redirects to the identity provider",
	"GET /v1/auth/oidc/callback": "completes the sign-in that creates the Helivanta session, so it cannot require one",

	// Liveness and readiness. Deliberately outside /v1 and unlimited: a
	// throttled or authenticated probe takes a healthy replica out of
	// service, which is the failure mode these exist to prevent.
	"GET /healthz": "liveness probe; an authenticated probe cannot report health before auth works",
	"GET /readyz":  "readiness probe; same reason, and it must answer during a dependency outage",
}

// MountReleaseAvailability mounts the bounded public onboarding display hint.
func MountReleaseAvailability(e *gin.Engine, handler gin.HandlerFunc) {
	mustHandler("GET /v1/auth/release-capabilities", handler)
	e.GET("/v1/auth/release-capabilities", handler)
}

// MountLoginResume mounts the post-setup sign-in continuation (#1778).
func MountLoginResume(e *gin.Engine, handler gin.HandlerFunc) {
	mustHandler("POST /v1/auth/login/resume", handler)
	e.POST("/v1/auth/login/resume", handler)
}

// MountOIDCHandshake mounts the server-side OIDC start and callback (#915).
func MountOIDCHandshake(e *gin.Engine, start, callback gin.HandlerFunc) {
	mustHandler("GET /v1/auth/oidc/start", start)
	mustHandler("GET /v1/auth/oidc/callback", callback)
	e.GET("/v1/auth/oidc/start", start)
	e.GET("/v1/auth/oidc/callback", callback)
}

// MountStaffSetup mounts only the recipient capability endpoint before sign-in.
func MountStaffSetup(e *gin.Engine, handler gin.HandlerFunc) {
	mustHandler("POST /v1/auth/staff-setup/:action", handler)
	e.POST("/v1/auth/staff-setup/:action", handler)
}

// MountUnauthenticated registers the routes that cannot sit behind the
// authenticated chain. It is a function rather than a literal in
// cmd/api/main.go for the same reason V1Chain is: run() opens a
// database, NATS and an OIDC provider before it builds a router, so nothing
// mounted there is reachable from a test, and a bypass nobody can
// enumerate is a bypass nobody reviews.
//
// /healthz and /readyz are not mounted here — httpserver.New owns them —
// but they are listed in UnauthenticatedRoutes because the arch test
// enumerates the whole engine and must account for every route on it.
//
// authRequest, password, factor, enroll and passwordChange (#854 Task 4 /
// #867 Task 4 / #948 / #856, iam.LoginUIHandlers' five methods) are
// accepted as plain
// gin.HandlerFunc rather than a concrete *iam.LoginUIHandlers, the same
// way login is — this package stays agnostic of any one module's types.
// cmd/api/main.go constructs the real loginclient.Client and wires all
// four from there.
//
// Every argument is required — a nil PANICS at boot, deliberately. An
// earlier version of this function accepted nil and simply skipped
// registering that route, so a route named in UnauthenticatedRoutes
// (claiming it is reachable, with no principal, by design) could
// silently NOT be mounted at all: TestUnauthenticatedAllowlistHasNoDeadEntries
// could not tell the difference, because its own harness always passes
// non-nil stubs regardless of what production actually wires. That is
// exactly the gap this control exists to prevent: a route that is
// declared but not served is not a smaller version of the bypass, it is
// login silently broken. A nil here — whether main.go has not been
// updated yet for a route this list already promises, or a wiring typo
// drops one of them by accident — surfaces as a boot failure
// instead, which per this repo's enforcement ladder (compile error >
// boot failure > CI failure > documented convention) is the correct
// rung: loud and at start-up, not silent and per-request.
func MountUnauthenticated(e *gin.Engine, login, authRequest, password, account, factor, enroll, passwordChange, branding, paymentsWebhook gin.HandlerFunc) {
	mustHandler("GET /v1/auth/branding/:tenant", branding)
	mustHandler("POST /v1/payments/webhooks/razorpay/:tenant/:account", paymentsWebhook)
	mustHandler("POST /v1/auth/login", login)
	mustHandler("GET /v1/auth/login/request/:id", authRequest)
	mustHandler("POST /v1/auth/login/password", password)
	mustHandler("POST /v1/auth/login/account", account)
	mustHandler("POST /v1/auth/login/factor", factor)
	mustHandler("POST /v1/auth/login/enroll", enroll)
	mustHandler("POST /v1/auth/login/password-change", passwordChange)

	e.GET("/v1/auth/branding/:tenant", branding)
	e.POST("/v1/payments/webhooks/razorpay/:tenant/:account", paymentsWebhook)
	e.POST("/v1/auth/login", login)
	e.GET("/v1/auth/login/request/:id", authRequest)
	e.POST("/v1/auth/login/password", password)
	e.POST("/v1/auth/login/account", account)
	e.POST("/v1/auth/login/factor", factor)
	e.POST("/v1/auth/login/enroll", enroll)
	e.POST("/v1/auth/login/password-change", passwordChange)
}

// mustHandler panics naming which UnauthenticatedRoutes entry a nil
// handler would have silently left unregistered. The route string, not
// just "handler was nil", is what makes the panic actionable — this
// function has five call sites, and a bare nil-pointer-shaped panic
// would leave whoever hits it grepping the diff to find out which one.
func mustHandler(route string, h gin.HandlerFunc) {
	if h == nil {
		panic("bootstrap.MountUnauthenticated: nil handler for " + route +
			" — every route in UnauthenticatedRoutes must actually be mounted, never silently skipped")
	}
}

// MountCustomerSignup mounts only receipt-bound signup and native-proof operations.
func MountCustomerSignup(e *gin.Engine, admission, start, status, verify, password, emailLink, passwordLink, signin, newReceipt gin.HandlerFunc) {
	mustHandler("POST /v1/auth/signup", admission)
	routes := []struct {
		method, path string
		handler      gin.HandlerFunc
	}{
		{"POST", "/v1/auth/signup/sign-in", signin},
		{"POST", "/v1/auth/signup/new", newReceipt},
		{"GET", "/v1/auth/signup", status}, {"POST", "/v1/auth/signup", start},
		{"POST", "/v1/auth/signup/verify-email", verify}, {"POST", "/v1/auth/signup/password", password},
		{"POST", "/v1/auth/signup/email-link", emailLink}, {"POST", "/v1/auth/signup/password-link", passwordLink},
	}
	for _, route := range routes {
		mustHandler(route.method+" "+route.path, route.handler)
		if route.method == "POST" && route.path == "/v1/auth/signup" {
			e.Handle(route.method, route.path, admission, route.handler)
		} else {
			e.Handle(route.method, route.path, route.handler)
		}
	}
}

// MountAccountDiscovery mounts only mailbox-bound identity discovery through Global API.
func MountAccountDiscovery(e *gin.Engine, start, verify, choices gin.HandlerFunc) {
	mustHandler("POST /v1/auth/accounts", start)
	mustHandler("POST /v1/auth/accounts/verify", verify)
	mustHandler("GET /v1/auth/accounts", choices)
	e.POST("/v1/auth/accounts", start)
	e.POST("/v1/auth/accounts/verify", verify)
	e.GET("/v1/auth/accounts", choices)
}

// MountPasswordRecovery exposes only dedicated browser-capability recovery through Global API.
func MountPasswordRecovery(e *gin.Engine, start, status, verify, prepare, cancel, password gin.HandlerFunc) {
	mustHandler("POST /v1/auth/password-recovery", start)
	mustHandler("GET /v1/auth/password-recovery", status)
	mustHandler("POST /v1/auth/password-recovery/verify", verify)
	mustHandler("POST /v1/auth/password-recovery/password", password)
	mustHandler("POST /v1/auth/password-recovery/prepare", prepare)
	mustHandler("POST /v1/auth/password-recovery/cancel", cancel)
	e.POST("/v1/auth/password-recovery", start)
	e.GET("/v1/auth/password-recovery", status)
	e.POST("/v1/auth/password-recovery/verify", verify)
	e.POST("/v1/auth/password-recovery/password", password)
	e.POST("/v1/auth/password-recovery/prepare", prepare)
	e.POST("/v1/auth/password-recovery/cancel", cancel)
}
