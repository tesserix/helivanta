package bootstrap

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/iam/loginclient"
	"github.com/tesserix/helivanta/internal/modules/practitioner"
	"github.com/tesserix/onboarding-service/api/customercontract"
)

// fakeUserStateChecker is a minimal iam.IdentityProvider for
// TestNewRegistryGivesIAMTheExactUserStateCheckerPassedIn below — this
// test is only about instance identity (require.Same), never about what
// either read actually answers, so a zero-value stub with no behaviour is
// enough.
type fakeUserStateChecker struct{}

func (*fakeUserStateChecker) UserState(context.Context, string, string) (loginclient.UserState, error) {
	return loginclient.UserStateActive, nil
}

func (*fakeUserStateChecker) UserCredentialState(context.Context, string, string) (loginclient.CredentialStatus, error) {
	return loginclient.CredentialStatus{MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}, State: loginclient.UserStateActive}, nil
}

func (*fakeUserStateChecker) UserProfile(context.Context, string, string) (loginclient.UserProfile, error) {
	return loginclient.UserProfile{}, nil
}

func (*fakeUserStateChecker) AssignmentCandidateIdentity(context.Context, string, string) (*customercontract.AssignmentCandidateIdentity, error) {
	return nil, nil
}

func (*fakeUserStateChecker) MembershipEligible(context.Context, string, string) (bool, error) {
	return true, nil
}

func (*fakeUserStateChecker) EndZitadelSession(context.Context, string) error { return nil }

func TestModulesReturnsIAMFirst(t *testing.T) {
	mods := Modules(nil, nil)
	require.NotEmpty(t, mods)
	require.Equal(t, "iam", mods[0].Name(), "iam must register first: it owns tenant membership")
}

func TestModulesHasNoDuplicateNames(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range Modules(nil, nil) {
		require.False(t, seen[m.Name()], "duplicate module name %q", m.Name())
		seen[m.Name()] = true
	}
}

func TestModulesIncludesWorkforce(t *testing.T) {
	var names []string
	for _, mod := range Modules(nil, nil) {
		names = append(names, mod.Name())
	}
	require.Contains(t, names, "workforce")
}

func TestNewRegistryRegistersEveryModule(t *testing.T) {
	reg, err := NewRegistry(nil, nil)
	require.NoError(t, err)
	require.Len(t, reg.All(), len(Modules(nil, nil)))
}

func TestNewRegistryIncludesProfessionalRegistrationOwner(t *testing.T) {
	reg, err := NewRegistry(nil, nil)
	require.NoError(t, err)
	var owner *practitioner.Module
	for _, mod := range reg.All() {
		if candidate, ok := mod.(*practitioner.Module); ok {
			owner = candidate
		}
	}
	require.NotNil(t, owner, "professional source must be registered in API and migration runtimes")
	var migrations []string
	for _, migration := range owner.Migrations() {
		migrations = append(migrations, migration.ID)
	}
	require.Contains(t, migrations, "0014_practitioner")
	require.Contains(t, migrations, "0016_practitioner")
	var permissions []string
	for _, grant := range owner.Permissions() {
		permissions = append(permissions, string(grant.Permission))
	}
	require.Contains(t, permissions, string(practitioner.PermRegistrationVerify))
	require.Contains(t, permissions, string(practitioner.PermRegistrationVerificationRevoke))
}

// TestNewRegistryGivesIAMTheExactCheckerPassedIn is the wiring guard for
// #781's actual defect: cmd/api/main.go constructs exactly ONE
// *iam.RevocationChecker and must hand that same instance to both
// bootstrap.NewRegistry (which threads it into iam.New) and
// authn.Middleware. Two separately constructed checkers would compile
// and pass nearly every other test in this suite while the module's
// sign-out/revoke handlers silently invalidate a cache the
// authentication path never reads — see
// TestModuleAndMiddlewareShareOneRevocationCheckerInstance in
// internal/modules/iam for the end-to-end version of this same proof.
func TestNewRegistryGivesIAMTheExactCheckerPassedIn(t *testing.T) {
	checker := iam.NewRevocationChecker(nil)

	reg, err := NewRegistry(checker, nil)
	require.NoError(t, err)

	var found *iam.Module
	for _, m := range reg.All() {
		if im, ok := m.(*iam.Module); ok {
			found = im
		}
	}
	require.NotNil(t, found, "iam module must be registered")
	require.Same(t, checker, found.CheckerForTest(),
		"bootstrap.NewRegistry must hand the iam module the exact checker instance the caller passed in")
}

// TestNewRegistryGivesIAMTheExactUserStateCheckerPassedIn mirrors
// TestNewRegistryGivesIAMTheExactCheckerPassedIn exactly, for the same
// reason and against the same blast radius, worse: cmd/api/main.go
// constructs exactly ONE *loginclient.Client (zitadelLoginClient) and
// must hand that same instance to bootstrap.NewRegistry, which threads
// it into iam.Module.SetUserStateChecker. Dropping that
// .SetUserStateChecker(userState) call entirely compiles, and go test
// ./... stays green, while POST /v1/auth/renew 503s for every clinician
// on every renewal — #916's own symptom, reintroduced by a silent wiring
// regression instead of a SameSite cookie policy (Review Round 1,
// IMPORTANT 2).
func TestNewRegistryGivesIAMTheExactUserStateCheckerPassedIn(t *testing.T) {
	userState := &fakeUserStateChecker{}

	reg, err := NewRegistry(nil, userState)
	require.NoError(t, err)

	var found *iam.Module
	for _, m := range reg.All() {
		if im, ok := m.(*iam.Module); ok {
			found = im
		}
	}
	require.NotNil(t, found, "iam module must be registered")
	require.Same(t, userState, found.UserStateCheckerForTest(),
		"bootstrap.NewRegistry must hand the iam module the exact userState checker instance the caller passed in")
	require.Same(t, userState, found.MembershipIdentityReaderForTest(), "membership eligibility must use the configured identity client")
	// Same login client for GET /me/profile (#1428): dropped, the account menu 503s for everyone.
	require.Same(t, userState, found.UserProfileReaderForTest(),
		"bootstrap.NewRegistry must hand the iam module the same identity provider as its profile reader")
	// Dropped, sign-out leaves every Zitadel session alive (#915 D4), logged only.
	require.Same(t, userState, found.ZitadelSessionEnderForTest(),
		"bootstrap.NewRegistry must hand the iam module the same identity provider to end Zitadel sessions")
}
