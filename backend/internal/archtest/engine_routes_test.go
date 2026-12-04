package archtest

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/bootstrap"
	"github.com/tesserix/helivanta/internal/httpserver"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
)

// TestEveryEngineRouteIsDeclaredOrAllowlisted closes the one hole in the
// repository's strongest routing control.
//
// platform.Router makes an undeclared route inexpressible: every route
// through it names a permission, and gets membership, authorization and
// rate limiting from the /v1 chain. But `engine.POST(...)` bypasses all
// of that — the route declares nothing, appears in no Declared() list,
// and is reachable with no principal, no tenant and no permission check.
// Until this test, nothing distinguished a deliberate bypass (the login
// endpoint, which cannot require the session it creates) from an
// accidental one, and nothing would have failed if a module author
// reached for the engine because a route "didn't fit" the Router.
//
// So: enumerate what is ACTUALLY registered on the engine — gin's own
// Routes(), not a list we maintain — and require every entry to be
// either declared through platform.Router or named in
// bootstrap.UnauthenticatedRoutes with a reason.
func TestEveryEngineRouteIsDeclaredOrAllowlisted(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// The same shape cmd/api builds: httpserver.New owns /healthz and
	// /readyz, every module registers through platform.Router on /v1, and
	// bootstrap.MountUnauthenticated adds the deliberate bypasses.
	srv := httpserver.New(nil, nil)
	api := platform.NewRouter(srv.Engine.Group("/v1"), dryRouteRegistrationChecker{}).WithCursorSealer(testutil.CursorSealer(t))
	for _, m := range allModules() {
		m.Routes(api, platform.Deps{})
	}
	// Stub, non-nil handlers for every mounted route: this test enumerates
	// what would be registered in production. main.go wires the real
	// loginclient-backed handlers for #854 Task 4's three login-ui
	// routes, #867 Task 4's factor route, #948's enrol route and #856's
	// password-change route; stubs stand in here only
	// because this test builds a router without a DB, NATS or OpenFGA.
	// Every one must still be REGISTERED, or this test would silently
	// stop pinning them.
	stub := func(c *gin.Context) { c.Status(http.StatusOK) }
	bootstrap.MountUnauthenticated(srv.Engine, stub, stub, stub, stub, stub, stub, stub, stub)
	bootstrap.MountCustomerSignup(srv.Engine, stub, stub, stub, stub, stub, stub, stub, stub, stub)
	bootstrap.MountReleaseAvailability(srv.Engine, stub)
	bootstrap.MountAccountDiscovery(srv.Engine, stub, stub, stub)
	bootstrap.MountPasswordRecovery(srv.Engine, stub, stub, stub, stub, stub, stub, stub)
	bootstrap.MountStaffSetup(srv.Engine, stub)
	bootstrap.MountLoginResume(srv.Engine, stub)
	bootstrap.MountOIDCHandshake(srv.Engine, stub, stub)

	declared := map[string]bool{}
	for _, dr := range api.Declared() {
		declared[dr.Method+" "+dr.Path] = true
	}

	for _, r := range srv.Engine.Routes() {
		key := r.Method + " " + r.Path
		if declared[key] {
			continue
		}
		reason, allowed := bootstrap.UnauthenticatedRoutes[key]
		require.Truef(t, allowed,
			"%s is registered on the gin engine but is neither declared through platform.Router "+
				"nor listed in bootstrap.UnauthenticatedRoutes. A route on the raw engine has no "+
				"permission declaration, no membership check and no rate limit — it is reachable by "+
				"anyone with no principal at all. Register it through platform.Router, or add it to "+
				"UnauthenticatedRoutes with the reason it cannot work any other way.", key)
		require.NotEmptyf(t, reason,
			"%s is allowlisted as unauthenticated with an empty reason; the reason is the review", key)
	}
}

// TestUnauthenticatedAllowlistHasNoDeadEntries is the reverse direction:
// an entry naming a route that no longer exists is stale permission
// nobody notices, and it makes the list read as larger and more
// frightening than it is.
func TestUnauthenticatedAllowlistHasNoDeadEntries(t *testing.T) {
	gin.SetMode(gin.TestMode)

	srv := httpserver.New(nil, nil)
	api := platform.NewRouter(srv.Engine.Group("/v1"), dryRouteRegistrationChecker{}).WithCursorSealer(testutil.CursorSealer(t))
	for _, m := range allModules() {
		m.Routes(api, platform.Deps{})
	}
	// Stub, non-nil handlers for every mounted route: this test enumerates
	// what would be registered in production. main.go wires the real
	// loginclient-backed handlers for #854 Task 4's three login-ui
	// routes, #867 Task 4's factor route, #948's enrol route and #856's
	// password-change route; stubs stand in here only
	// because this test builds a router without a DB, NATS or OpenFGA.
	// Every one must still be REGISTERED, or this test would silently
	// stop pinning them.
	stub := func(c *gin.Context) { c.Status(http.StatusOK) }
	bootstrap.MountUnauthenticated(srv.Engine, stub, stub, stub, stub, stub, stub, stub, stub)
	bootstrap.MountCustomerSignup(srv.Engine, stub, stub, stub, stub, stub, stub, stub, stub, stub)
	bootstrap.MountReleaseAvailability(srv.Engine, stub)
	bootstrap.MountAccountDiscovery(srv.Engine, stub, stub, stub)
	bootstrap.MountPasswordRecovery(srv.Engine, stub, stub, stub, stub, stub, stub, stub)
	bootstrap.MountStaffSetup(srv.Engine, stub)
	bootstrap.MountLoginResume(srv.Engine, stub)
	bootstrap.MountOIDCHandshake(srv.Engine, stub, stub)

	onEngine := map[string]bool{}
	for _, r := range srv.Engine.Routes() {
		onEngine[r.Method+" "+r.Path] = true
	}

	for key, reason := range bootstrap.UnauthenticatedRoutes {
		require.Truef(t, onEngine[key],
			"bootstrap.UnauthenticatedRoutes names %q (%s) but no such route is registered — "+
				"remove it, or fix the typo that is silently exempting nothing", key, reason)
	}
}
