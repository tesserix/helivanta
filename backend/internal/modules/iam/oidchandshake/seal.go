// Package oidchandshake holds the server-side OIDC handshake state between
// GET /v1/auth/oidc/start and its callback (#915 spec D2): one sealed,
// short-lived cookie, so the browser never holds the state, nonce or PKCE
// verifier in readable form.
package oidchandshake

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

const (
	// CookieName is the sealed handshake cookie. Its Path is CookiePath, so
	// the browser sends it only to start and callback.
	CookieName = "helivanta_oidc"
	CookiePath = "/api/v1/auth/oidc"
	// Lifetime is how long a started sign-in survives, the same hour the
	// browser flow allowed (staleStateAgeInSeconds, #1767): a first sign-in
	// includes setting up an authenticator app.
	Lifetime = 60 * time.Minute
	// MaxCookieBytes is the largest name=value this package mints. Browsers
	// drop cookies past about 4096 bytes without an error, which would
	// strand the person at the callback; refusing at mint is loud instead.
	MaxCookieBytes = 3800

	hkdfLabel = "helivanta-oidc-handshake-v1"
	// ClockSkew tolerates replicas whose clocks disagree slightly.
	ClockSkew = time.Minute
)

var (
	// ErrInvalid is any seal that does not open: tampered, from another key,
	// malformed, or from the future.
	ErrInvalid = errors.New("oidchandshake: invalid handshake cookie")
	// ErrExpired is a seal that opened but is older than Lifetime.
	ErrExpired = errors.New("oidchandshake: handshake expired")
	// ErrTooLarge is a payload whose cookie would exceed MaxCookieBytes.
	ErrTooLarge = errors.New("oidchandshake: handshake cookie too large")
)

// Payload is what the cookie carries. IssuedAt is Unix seconds.
type Payload struct {
	State     string `json:"state"`
	Nonce     string `json:"nonce"`
	Verifier  string `json:"verifier"`
	Purpose   string `json:"purpose"`
	Tenant    string `json:"tenant,omitempty"`
	LoginHint string `json:"login_hint,omitempty"`
	IssuedAt  int64  `json:"issued_at"`
}

// Sealer seals and opens Payloads with AES-256-GCM.
type Sealer struct {
	aead cipher.AEAD
	now  func() time.Time
}

// NewSealer derives the handshake key from the session signing key's seed
// with HKDF-SHA256 under its own info string, so the derived key can never
// be confused with the signing key itself. now may be nil (time.Now).
func NewSealer(signingSeed []byte, now func() time.Time) (*Sealer, error) {
	// Fail closed: a short or empty seed would derive a guessable key.
	if len(signingSeed) < 32 {
		return nil, errors.New("oidchandshake: signing key seed must be at least 32 bytes")
	}
	key, err := hkdf.Key(sha256.New, signingSeed, nil, hkdfLabel, 32)
	if err != nil {
		return nil, fmt.Errorf("oidchandshake: derive key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("oidchandshake: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("oidchandshake: gcm: %w", err)
	}
	if now == nil {
		now = time.Now
	}
	return &Sealer{aead: aead, now: now}, nil
}

// Seal stamps IssuedAt and returns the cookie value. It refuses a value
// whose cookie would exceed MaxCookieBytes, naming the byte count, and
// warns at 90% so growth is seen before it refuses.
func (s *Sealer) Seal(ctx context.Context, p Payload) (string, error) {
	p.IssuedAt = s.now().Unix()
	plain, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("oidchandshake: encode: %w", err)
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("oidchandshake: nonce: %w", err)
	}
	value := base64.RawURLEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, []byte(hkdfLabel)))
	size := len(CookieName) + 1 + len(value)
	if size > MaxCookieBytes {
		return "", fmt.Errorf("%w: %d bytes, limit %d", ErrTooLarge, size, MaxCookieBytes)
	}
	if size*10 >= MaxCookieBytes*9 {
		slog.WarnContext(ctx, "oidc handshake cookie near its size limit", "bytes", size, "limit", MaxCookieBytes)
	}
	return value, nil
}

// Open returns the payload of a value Seal produced, refusing anything
// tampered or older than Lifetime. Expiry is judged here, from IssuedAt,
// not left to the cookie's Max-Age, which the browser alone enforces.
func (s *Sealer) Open(value string) (Payload, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) < s.aead.NonceSize()+s.aead.Overhead() {
		return Payload{}, ErrInvalid
	}
	nonce, sealed := raw[:s.aead.NonceSize()], raw[s.aead.NonceSize():]
	plain, err := s.aead.Open(nil, nonce, sealed, []byte(hkdfLabel))
	if err != nil {
		return Payload{}, ErrInvalid
	}
	var p Payload
	if err := json.Unmarshal(plain, &p); err != nil || p.State == "" || p.Nonce == "" || p.Verifier == "" || p.IssuedAt <= 0 {
		return Payload{}, ErrInvalid
	}
	issued := time.Unix(p.IssuedAt, 0)
	now := s.now()
	if issued.After(now.Add(ClockSkew)) {
		return Payload{}, ErrInvalid
	}
	if now.Sub(issued) > Lifetime {
		return Payload{}, ErrExpired
	}
	return p, nil
}
