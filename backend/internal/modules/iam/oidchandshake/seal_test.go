package oidchandshake

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func seed(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

func payload() Payload {
	return Payload{State: "s", Nonce: "n", Verifier: "v", Purpose: "workspace-login", Tenant: "11111111-1111-1111-1111-111111111111", LoginHint: "a@example.test"}
}

func TestSealRoundTrips(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	s, err := NewSealer(seed(1), func() time.Time { return at })
	require.NoError(t, err)
	value, err := s.Seal(context.Background(), payload())
	require.NoError(t, err)
	require.NotContains(t, value, "a@example.test", "the payload must not be readable in the cookie")

	got, err := s.Open(value)
	require.NoError(t, err)
	want := payload()
	want.IssuedAt = at.Unix()
	require.Equal(t, want, got)
}

func TestOpenRefusesATamperedSeal(t *testing.T) {
	s, err := NewSealer(seed(1), nil)
	require.NoError(t, err)
	value, err := s.Seal(context.Background(), payload())
	require.NoError(t, err)
	raw, err := base64.RawURLEncoding.DecodeString(value)
	require.NoError(t, err)
	for _, i := range []int{0, len(raw) / 2, len(raw) - 1} {
		flipped := bytes.Clone(raw)
		flipped[i] ^= 0x01
		_, err := s.Open(base64.RawURLEncoding.EncodeToString(flipped))
		require.ErrorIs(t, err, ErrInvalid, "byte %d", i)
	}
	for _, bad := range []string{"", "not base64!", "AAAA"} {
		_, err := s.Open(bad)
		require.ErrorIs(t, err, ErrInvalid, bad)
	}
}

func TestOpenRefusesASealFromAnotherKey(t *testing.T) {
	a, err := NewSealer(seed(1), nil)
	require.NoError(t, err)
	b, err := NewSealer(seed(2), nil)
	require.NoError(t, err)
	value, err := a.Seal(context.Background(), payload())
	require.NoError(t, err)
	_, err = b.Open(value)
	require.ErrorIs(t, err, ErrInvalid)
}

func TestOpenEnforcesTheLifetimeFromIssuedAt(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	now := at
	s, err := NewSealer(seed(1), func() time.Time { return now })
	require.NoError(t, err)
	value, err := s.Seal(context.Background(), payload())
	require.NoError(t, err)

	now = at.Add(Lifetime)
	_, err = s.Open(value)
	require.NoError(t, err, "the last second of the lifetime still opens")

	now = at.Add(Lifetime + time.Second)
	_, err = s.Open(value)
	require.ErrorIs(t, err, ErrExpired)

	now = at.Add(-2 * ClockSkew)
	_, err = s.Open(value)
	require.ErrorIs(t, err, ErrInvalid, "a seal from the future is refused")
}

func TestSealRefusesAnOversizedCookieNamingItsSize(t *testing.T) {
	s, err := NewSealer(seed(1), nil)
	require.NoError(t, err)
	p := payload()
	p.LoginHint = strings.Repeat("x", MaxCookieBytes)
	_, err = s.Seal(context.Background(), p)
	require.ErrorIs(t, err, ErrTooLarge)
	require.Regexp(t, `\d+ bytes, limit 3800`, err.Error())
}

func TestSealWarnsNearTheLimit(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	s, err := NewSealer(seed(1), nil)
	require.NoError(t, err)
	_, err = s.Seal(context.Background(), payload())
	require.NoError(t, err)
	require.NotContains(t, logs.String(), "near its size limit")

	// Grow the hint until the cookie is between 90% and 100% of the limit.
	p := payload()
	for size := 0; size*10 < MaxCookieBytes*9; {
		p.LoginHint += strings.Repeat("x", 16)
		value, err := s.Seal(context.Background(), p)
		if errors.Is(err, ErrTooLarge) {
			t.Fatal("skipped past the warning band")
		}
		require.NoError(t, err)
		size = len(CookieName) + 1 + len(value)
	}
	require.Contains(t, logs.String(), "near its size limit")
}

func TestNewSealerRefusesAShortSeed(t *testing.T) {
	_, err := NewSealer(make([]byte, 31), nil)
	require.Error(t, err)
}
