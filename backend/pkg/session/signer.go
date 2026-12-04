package session

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrNoSigningKey is returned by NewSigner whenever it is asked to
// build a Signer that could mint without a real, fully-configured
// Ed25519 identity. Minting is a data/identity control (engineering
// principles §3) and fails closed: there is no such thing as a Signer
// that "mostly" has a key.
var ErrNoSigningKey = errors.New("session: no signing key configured")

// maxZitadelSessionIDLength bounds Claims.ZitadelSessionID at mint.
const maxZitadelSessionIDLength = 128

// Signer mints Helivanta session tokens.
//
// Ed25519 (EdDSA) only, deliberately — spec D5: asymmetric signing so
// that a verifier, which only ever holds the public key, can never
// also mint. A shared HMAC secret would make anything that can verify
// a token also able to forge one, which becomes a privilege escalation
// the moment a service is extracted (ADR-0005). Pinning to a single
// algorithm also means there is no algorithm negotiation for a Signer
// to get wrong.
type Signer struct {
	key    ed25519.PrivateKey
	kid    string
	issuer string
	ttl    time.Duration
}

// NewSigner builds a Signer bound to one Ed25519 private key, one kid
// (carried in the token header from the start so key rotation is not
// precluded later — rotation itself is out of scope here), one issuer,
// and one token lifetime.
//
// Every argument is validated and a partially-configured Signer is
// refused outright: minting with no key must be an error, never a
// token, and the same holds for an empty kid, empty issuer or
// non-positive ttl — each is a way this Signer could later mint a
// credential nothing can meaningfully verify or expire.
func NewSigner(key ed25519.PrivateKey, kid, issuer string, ttl time.Duration) (*Signer, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("%w: expected a %d-byte ed25519 private key, got %d bytes",
			ErrNoSigningKey, ed25519.PrivateKeySize, len(key))
	}
	if kid == "" {
		return nil, fmt.Errorf("%w: kid is required", ErrNoSigningKey)
	}
	if issuer == "" {
		return nil, fmt.Errorf("%w: issuer is required", ErrNoSigningKey)
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("%w: ttl must be positive, got %s", ErrNoSigningKey, ttl)
	}
	return &Signer{key: key, kid: kid, issuer: issuer, ttl: ttl}, nil
}

// Mint issues a new Helivanta session token for subject in tenantID.
//
// authTime is carried through into the token's auth_time claim
// UNMODIFIED — it is never set to time.Now() here. authTime means "when
// did this human last authenticate"; the #781 revocation watermark
// compares a token's auth_time against a per-subject revoked-after
// mark, and re-minting on tenant switch must not launder an old
// authentication into a fresh one by resetting it.
//
// idleDeadline is carried through into the token's idle_deadline claim
// the same way, for a different reason (spec D3, #848): it is when
// this session stops being usable without further human interaction.
// Mint takes it as a required parameter rather than computing
// "time.Now() + 15m" itself, deliberately, so that every caller states
// what it is doing. Renewal (every 5 minutes, D4a) must pass the
// deadline it already had; only the explicit activity endpoint may
// compute a new one. A Mint that defaulted this would let an untouched
// tab renew itself forever and the idle timeout would never fire, all
// while looking implemented.
//
// recoveryGeneration is copied from owner admission or the verified application
// principal. UUID validation here is not authority to admit that generation.
//
// zitadelSessionID is the id_token's `sid` (#915 spec D4), carried forward by
// every re-mint exactly as authTime is; "" when the caller never saw one. It
// is a required positional argument so that a re-mint cannot silently drop
// it: dropping it would leave sign-out unable to end the Zitadel session.
//
// Mint deliberately does NOT refuse an idleDeadline already in the
// past. That is not an oversight: renewal must be able to re-mint a
// session whose deadline just lapsed a moment ago, so that
// authn.Middleware stays the single place that decides "idle-expired".
// Refusing here would split that decision across two layers, expose it
// to clock skew between instances, and tempt a caller into
// recomputing the deadline just to dodge the error — which is exactly
// the D3 failure (renewal silently extending an untouched session)
// this design exists to prevent.
func (s *Signer) Mint(subject, tenantID string, authTime, idleDeadline time.Time, recoveryGeneration, zitadelSessionID string) (string, error) {
	if len(s.key) != ed25519.PrivateKeySize {
		return "", ErrNoSigningKey
	}
	if subject == "" {
		return "", errors.New("session: subject is required to mint")
	}
	if tenantID == "" {
		return "", errors.New("session: tenant_id is required to mint")
	}
	if authTime.IsZero() {
		return "", errors.New("session: auth_time is required to mint")
	}
	if !validRecoveryGeneration(recoveryGeneration) {
		return "", errors.New("session: invalid recovery generation")
	}
	// Bounded so a malformed upstream value cannot grow every cookie; a
	// Zitadel sid is an 18-digit snowflake.
	if len(zitadelSessionID) > maxZitadelSessionIDLength {
		return "", errors.New("session: zitadel session id too long")
	}
	// idleDeadline.Unix() <= 0 catches the Unix-epoch sentinel
	// (1970-01-01T00:00:00Z and earlier) in addition to IsZero()'s
	// Go zero value (year 1): Verify refuses claims.IdleDeadline == 0,
	// so a Mint that only checked IsZero() could sign a token carrying
	// exactly the epoch and hand back a credential Verify always
	// refuses — nothing can meaningfully verify a token minted with
	// that value, which is precisely what NewSigner's own validation
	// exists to prevent for a signing key.
	if idleDeadline.IsZero() || idleDeadline.Unix() <= 0 {
		return "", errors.New("session: idle_deadline is required to mint")
	}

	now := time.Now().UTC()
	claims := tokenClaims{
		TenantID:           tenantID,
		AuthTime:           authTime.Unix(),
		IdleDeadline:       idleDeadline.Unix(),
		RecoveryGeneration: generationClaim(recoveryGeneration),
		ZitadelSessionID:   zitadelSessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			Issuer:    s.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = s.kid

	signed, err := token.SignedString(s.key)
	if err != nil {
		return "", fmt.Errorf("session: sign token: %w", err)
	}
	return signed, nil
}
