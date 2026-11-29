package session_test

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

// #915 spec D4: the id_token's sid rides in the session so sign-out can end
// the Zitadel session server-side.
func TestZitadelSessionIDSurvivesMintAndVerify(t *testing.T) {
	signer, verifier, _, _ := newSignerVerifier(t)
	raw, err := signer.Mint("staff", "tenant-a", fixedAuthTime(), fixedIdleDeadline(), "", "386320787679739123")
	require.NoError(t, err)
	claims, err := verifier.Verify(raw)
	require.NoError(t, err)
	require.Equal(t, "386320787679739123", claims.ZitadelSessionID)
}

// A session minted before #915 has no zitadel_sid and must keep verifying:
// refusing it would sign everyone out at deploy for no security gain.
func TestATokenWithoutAZitadelSessionStillVerifies(t *testing.T) {
	_, verifier, _, key := newSignerVerifier(t)
	claims := jwt.MapClaims{"sub": "staff", "tenant_id": "tenant-a", "auth_time": fixedAuthTime().Unix(), "idle_deadline": fixedIdleDeadline().Unix(), "iss": testIssuer, "iat": time.Now().Unix(), "exp": time.Now().Add(testTTL).Unix()}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = testKID
	raw, err := token.SignedString(key)
	require.NoError(t, err)
	got, err := verifier.Verify(raw)
	require.NoError(t, err)
	require.Empty(t, got.ZitadelSessionID)
}

func TestMintRefusesAnOverlongZitadelSessionID(t *testing.T) {
	signer, _, _, _ := newSignerVerifier(t)
	_, err := signer.Mint("staff", "tenant-a", fixedAuthTime(), fixedIdleDeadline(), "", strings.Repeat("9", 129))
	require.Error(t, err)
	_, err = signer.Mint("staff", "tenant-a", fixedAuthTime(), fixedIdleDeadline(), "", strings.Repeat("9", 128))
	require.NoError(t, err)
}
