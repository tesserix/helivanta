package iam_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam/loginclient"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/ratelimit"
	"github.com/tesserix/onboarding-service/api/customercontract"
)

func TestLoginCannotAdmitPasswordOnlyIntoRetainedMFARecovery(t *testing.T) {
	for _, state := range []string{"blocked", "enrollment_required", "completed"} {
		t.Run(state, func(t *testing.T) {
			roles := &fakeRoleListerLogin{bindings: map[string][]authz.RoleBinding{"user-1": {{TenantID: tenantA, Role: authz.RoleNurse}}}}
			provider := &loginCredentialState{observation: loginclient.CredentialStatus{State: loginclient.UserStateActive, MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: state, GenerationID: "019f39c2-1738-7998-b5de-6d4214f614e0"}}}
			r, _ := loginHarnessWithIdentity(t, fakeZitadelVerifier{subject: "user-1", authTime: time.Now()}, roles, nil, ratelimit.Rule{}, provider)
			response := signIn(t, r, "")
			require.Equal(t, "credential_not_current", refusalOf(response))
			require.Empty(t, response.Result().Cookies(), "fresh password time alone cannot admit a recovery generation")
		})
	}
}

func TestLoginRefusesAReplayedNativeTokenAfterPasswordRecovery(t *testing.T) {
	authenticated := time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Second)
	for _, tc := range []struct {
		name        string
		observation loginclient.CredentialStatus
		err         error
		stage       string
	}{
		{"before_reset", loginclient.CredentialStatus{MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}, State: loginclient.UserStateActive, PasswordChangedAt: authenticated.Add(time.Minute)}, nil, "credential_not_current"},
		{"exact_boundary", loginclient.CredentialStatus{MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}, State: loginclient.UserStateActive, PasswordChangedAt: authenticated}, nil, "credential_not_current"},
		{"same_second", loginclient.CredentialStatus{MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}, State: loginclient.UserStateActive, PasswordChangedAt: authenticated.Add(100 * time.Millisecond)}, nil, "credential_not_current"},
		{"fresh_proof", loginclient.CredentialStatus{MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}, State: loginclient.UserStateActive, PasswordChangedAt: authenticated.Add(-time.Nanosecond)}, nil, ""},
		{"passwordless", loginclient.CredentialStatus{MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}, State: loginclient.UserStateActive}, nil, ""},
		{"inactive", loginclient.CredentialStatus{State: loginclient.UserStateInactive}, nil, "credential_not_current"},
		{"unrecognized", loginclient.CredentialStatus{}, nil, "identity_unavailable"},
		{"provider_unavailable", loginclient.CredentialStatus{}, errors.New("private source failure"), "identity_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &loginCredentialState{observation: tc.observation, err: tc.err}
			roles := &fakeRoleListerLogin{bindings: map[string][]authz.RoleBinding{"user-1": {{TenantID: tenantA, Role: authz.RoleNurse}}}}
			router, verifier := loginHarnessWithIdentity(t, fakeZitadelVerifier{subject: "user-1", authTime: authenticated}, roles, nil, ratelimit.Rule{}, provider)
			response := signIn(t, router, "")
			require.Equal(t, tc.stage, refusalOf(response))
			require.Equal(t, 1, provider.calls)
			require.Equal(t, tenantA, provider.tenant)
			require.Equal(t, "user-1", provider.subject)
			cookies := sessionCookies(response)
			if tc.stage != "" {
				require.Empty(t, cookies)
				return
			}
			require.Len(t, cookies, 1)
			claims, err := verifier.Verify(cookies[0].Value)
			require.NoError(t, err)
			require.Equal(t, authenticated, claims.AuthTime)
		})
	}
}

func TestLoginCannotReadCredentialEvidenceForAnInaccessibleTenant(t *testing.T) {
	provider := &loginCredentialState{observation: loginclient.CredentialStatus{MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}, State: loginclient.UserStateActive}}
	roles := &fakeRoleListerLogin{bindings: map[string][]authz.RoleBinding{"user-1": {{TenantID: tenantA, Role: authz.RoleNurse}}}}
	router, _ := loginHarnessWithIdentity(t, fakeZitadelVerifier{subject: "user-1", authTime: time.Now()}, roles, nil, ratelimit.Rule{}, provider)
	response := signIn(t, router, tenantB)
	require.Equal(t, "no_accessible_tenant", refusalOf(response))
	require.Zero(t, provider.calls)
}

func TestLoginFailsClosedWithoutCredentialEvidence(t *testing.T) {
	roles := &fakeRoleListerLogin{bindings: map[string][]authz.RoleBinding{"user-1": {{TenantID: tenantA, Role: authz.RoleNurse}}}}
	router, _ := loginHarnessWithIdentity(t, fakeZitadelVerifier{subject: "user-1", authTime: time.Now()}, roles, nil, ratelimit.Rule{}, nil)
	response := signIn(t, router, "")
	requireRefused(t, response, "identity_unavailable")
}

func TestLoginRechecksMembershipAfterNativeCredentialRead(t *testing.T) {
	roles := &fakeRoleListerLogin{bindings: map[string][]authz.RoleBinding{"user-1": {{TenantID: tenantA, Role: authz.RoleNurse}}}}
	provider := &loginCredentialState{observation: loginclient.CredentialStatus{MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}, State: loginclient.UserStateActive}, during: func() { roles.bindings = nil }}
	router, _ := loginHarnessWithIdentity(t, fakeZitadelVerifier{subject: "user-1", authTime: time.Now()}, roles, nil, ratelimit.Rule{}, provider)
	response := signIn(t, router, "")
	requireRefused(t, response, "no_accessible_tenant")
	require.Equal(t, 2, roles.calls)
}
