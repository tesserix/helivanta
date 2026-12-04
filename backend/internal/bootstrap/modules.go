// Package bootstrap builds the module registry shared by every entrypoint
// that needs one. Before this package existed, cmd/api/main.go hand-wrote
// the []platform.Module{...} literal and cmd/migrate would have had to
// hand-write a second copy of the same list — a drift hazard with no test
// to catch it. Both commands now call Modules() (or NewRegistry()) so the
// list is declared exactly once.
//
// internal/archtest/arch_test.go keeps its own hand-maintained
// allModules() independent of this package on purpose: it is the
// approved-module list a reviewer edits by hand, and
// TestMainRegistersExactlyAllModules fails CI the moment Modules() here
// and allModules() there disagree.
package bootstrap

import (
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
	"github.com/tesserix/helivanta/internal/modules/reference"
	"github.com/tesserix/helivanta/internal/modules/supply"
	"github.com/tesserix/helivanta/internal/modules/workforce"
	"github.com/tesserix/helivanta/internal/modules/workspace"
	"github.com/tesserix/helivanta/internal/platform"
)

// Modules returns every registered module, in registration order. iam
// must stay first: it owns tenant membership, and the reconciler grants
// tenant_admin its permissions before any other module assumes a member
// row exists.
//
// revocationChecker is handed straight to iam.New so the iam module's
// sign-out/revoke handlers and broadcast consumer invalidate the SAME
// cache instance pkg/authn.Middleware reads on every request (#781).
// cmd/api constructs exactly one *iam.RevocationChecker and passes it
// both here and to authn.Middleware; cmd/migrate, which never serves a
// request, passes nil.
//
// userState is handed to iam.Module.SetUserStateChecker so POST
// /v1/auth/renew (#916, design spec D3) re-checks the SAME Zitadel
// login-client PAT identity cmd/api constructs once, rather than a
// second client. cmd/migrate, which never serves a request, passes nil.
// The same client reads profiles for GET /v1/iam/me/profile (#1428), and
// ends the Zitadel session on sign-out (#915 spec D4).
func Modules(revocationChecker *iam.RevocationChecker, userState iam.IdentityProvider) []platform.Module {
	return []platform.Module{
		iam.New(revocationChecker).SetUserStateChecker(userState).SetUserProfileReader(userState).SetMembershipIdentityReader(userState).SetAssignmentIdentityReader(userState).SetZitadelSessionEnder(userState),
		reference.New(),
		emergency.New(),
		drugmaster.New(),
		practitioner.New(),
		medicore.New(), mediconnect.New(), privacy.New(),
		pharmacy.New(), payments.New(), billing.New(),
		supply.New(),
		lab.New(),
		patientmaster.New(),
		workforce.New(), workspace.New(), organization.New(),
	}
}

// NewRegistry builds a *platform.Registry pre-populated with
// Modules(revocationChecker, userState). Both cmd/api and cmd/migrate
// call this instead of hand-rolling the registration loop.
func NewRegistry(revocationChecker *iam.RevocationChecker, userState iam.IdentityProvider) (*platform.Registry, error) {
	reg := platform.NewRegistry()
	for _, m := range Modules(revocationChecker, userState) {
		if err := reg.Register(m); err != nil {
			return nil, err
		}
	}
	return reg, nil
}
