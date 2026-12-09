package iam

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/iam/oidchandshake"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/ratelimit"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const (
	accountHandshakeCookie   = "__Host-helivanta_account_handshake"
	accountOrigin            = "https://dev.helivanta.app"
	accountIssuer            = "https://cognito-idp.ap-south-1.amazonaws.com/ap-south-1_LLvIpJE4a"
	accountHosted            = "https://helivanta-development-737498657979.auth.ap-south-1.amazoncognito.com"
	accountClientID          = "2vfqb6mjvrb3u8i32qpnlhro5t"
	identityCookie           = "__Host-helivanta_account_identity"
	accessCookie             = "__Host-helivanta_account_access"
	refreshCookie            = "__Host-helivanta_account_refresh"
	accountHandshakeLifetime = 10 * time.Minute
)

var errAccountProviderUnavailable = errors.New("iam: account provider unavailable")

var accountTokenPattern = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]+$`)

// AccountDeps is the identity-only development surface; it cannot issue clinical sessions.
type AccountDeps struct {
	DB          *tenantdb.DB
	SigningSeed []byte
	HTTPClient  *http.Client
	Now         func() time.Time
}
type accountHandler struct {
	db       *tenantdb.DB
	ledger   *handshakeLedger
	seal     *oidchandshake.Sealer
	verifier authn.TokenVerifier
	oauth    oauth2.Config
	client   *http.Client
	now      func() time.Time
	limiter  *ratelimit.Memory
}
type accountIdentity struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

// NewDevelopmentAccountHandlers exposes only Cognito identity, never tenant membership or clinical authority.
func NewDevelopmentAccountHandlers(ctx context.Context, d AccountDeps) (http.Handler, error) {
	if d.DB == nil {
		return nil, errors.New("iam: account database unavailable")
	}
	now := d.Now
	if now == nil {
		now = time.Now
	}
	seal, err := oidchandshake.NewSealer(d.SigningSeed, now)
	if err != nil {
		return nil, errors.New("iam: account signing configuration unavailable")
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if d.HTTPClient != nil {
		client.Transport = d.HTTPClient.Transport
	}
	verifier, err := authn.NewCognitoVerifier(context.WithValue(ctx, oauth2.HTTPClient, client), accountIssuer, accountClientID)
	if err != nil {
		return nil, errors.New("iam: account identity provider unavailable")
	}
	h := &accountHandler{db: d.DB, ledger: &handshakeLedger{db: d.DB}, seal: seal, verifier: verifier, client: client, now: now, limiter: ratelimit.NewMemory(16), oauth: oauth2.Config{ClientID: accountClientID, RedirectURL: accountOrigin + "/api/v1/auth/oidc/callback", Scopes: []string{"openid", "profile", "email"}, Endpoint: oauth2.Endpoint{AuthURL: accountHosted + "/oauth2/authorize", TokenURL: accountHosted + "/oauth2/token", AuthStyle: oauth2.AuthStyleInParams}}}
	return http.HandlerFunc(h.serve), nil
}
func (h *accountHandler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch r.Method + " " + r.URL.Path {
	case "GET /healthz":
		accountJSON(w, 200, map[string]string{"status": "healthy"})
	case "GET /readyz":
		if err := h.db.WithSystem(r.Context(), func(tx *gorm.DB) error {
			return tx.Exec("SELECT state_hash, expires_at FROM iam_oidc_handshakes LIMIT 0").Error
		}); err != nil {
			accountError(w, 503)
			return
		}
		accountJSON(w, 200, map[string]string{"status": "ready"})
	case "GET /v1/auth/oidc/start":
		h.startAccount(w, r)
	case "GET /v1/auth/oidc/callback":
		h.callbackAccount(w, r)
	case "GET /v1/auth/account":
		h.account(w, r)
	case "POST /v1/auth/account/sign-out":
		h.signOutAccount(w, r)
	default:
		accountError(w, 404)
	}
}
func (h *accountHandler) budget(w http.ResponseWriter, action string) bool {
	d := h.limiter.Allow("development-account:"+action, ratelimit.Rule{Rate: 30, Burst: 10, Per: time.Minute}, h.now())
	if !d.Allowed {
		w.Header().Set("Retry-After", "5")
		accountError(w, 429)
	}
	return d.Allowed
}
func (h *accountHandler) startAccount(w http.ResponseWriter, r *http.Request) {
	if dest := r.Header.Get("Sec-Fetch-Dest"); (dest != "" && dest != "document") || r.Header.Get("Rsc") != "" || r.Header.Get("Next-Router-Prefetch") != "" || strings.Contains(r.Header.Get("Sec-Purpose"), "prefetch") || r.Header.Get("Purpose") == "prefetch" {
		w.WriteHeader(204)
		return
	}
	if !h.budget(w, "start") {
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) > 1 || (q.Get("method") != "" && q.Get("method") != "email") || len(q["method"]) > 1 {
		accountError(w, 400)
		return
	}
	if len(q) == 1 {
		if _, ok := q["method"]; !ok {
			accountError(w, 400)
			return
		}
	}
	p := oidchandshake.Payload{State: oauth2.GenerateVerifier(), Nonce: oauth2.GenerateVerifier(), Verifier: oauth2.GenerateVerifier(), Purpose: "account"}
	value, err := h.seal.Seal(r.Context(), p)
	if err != nil {
		accountError(w, 503)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: accountHandshakeCookie, Value: value, Path: "/", MaxAge: int(accountHandshakeLifetime.Seconds()), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(p.Verifier), oauth2.SetAuthURLParam("nonce", p.Nonce), oauth2.SetAuthURLParam("prompt", "login")}
	if q.Get("method") == "" {
		opts = append(opts, oauth2.SetAuthURLParam("identity_provider", "Google"))
	}
	http.Redirect(w, r, h.oauth.AuthCodeURL(p.State, opts...), http.StatusFound)
}
func (h *accountHandler) callbackAccount(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: accountHandshakeCookie, Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	refuse := func() { http.Redirect(w, r, "/login?reason=signin", http.StatusSeeOther) }
	if !h.budget(w, "callback") {
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 || len(q["code"]) != 1 || q.Get("error") != "" || len(q.Get("code")) > 4096 {
		refuse()
		return
	}
	cookie, err := r.Cookie(accountHandshakeCookie)
	if err != nil {
		refuse()
		return
	}
	p, err := h.seal.Open(cookie.Value)
	if err != nil || p.Purpose != "account" || p.Tenant != "" || h.now().Sub(time.Unix(p.IssuedAt, 0)) > accountHandshakeLifetime || subtle.ConstantTimeCompare([]byte(p.State), []byte(q.Get("state"))) != 1 {
		refuse()
		return
	}
	used, err := h.ledger.consume(r.Context(), p.State, time.Unix(p.IssuedAt, 0).Add(accountHandshakeLifetime))
	if err != nil || !used {
		refuse()
		return
	}
	tokens, err := h.oauth.Exchange(context.WithValue(r.Context(), oauth2.HTTPClient, h.client), q.Get("code"), oauth2.VerifierOption(p.Verifier))
	if err != nil {
		refuse()
		return
	}
	rawID, ok := tokens.Extra("id_token").(string)
	if !ok || !accountCookieToken(rawID) || !accountCookieToken(tokens.AccessToken) || !accountCookieToken(tokens.RefreshToken) || tokens.Expiry.IsZero() {
		refuse()
		return
	}
	identity, err := h.verifier.Verify(r.Context(), rawID)
	if err != nil || subtle.ConstantTimeCompare([]byte(identity.Nonce), []byte(p.Nonce)) != 1 {
		refuse()
		return
	}
	if _, err = h.userInfo(r.Context(), tokens.AccessToken, identity.Subject); err != nil {
		refuse()
		return
	}
	lifetime := min(int(tokens.Expiry.Sub(h.now()).Seconds()), 900)
	if lifetime <= 0 {
		refuse()
		return
	}
	for name, value := range map[string]string{identityCookie: rawID, accessCookie: tokens.AccessToken, refreshCookie: tokens.RefreshToken} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: lifetime, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}
func (h *accountHandler) account(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		accountError(w, 400)
		return
	}
	id, err := r.Cookie(identityCookie)
	if err != nil || !accountCookieToken(id.Value) {
		accountError(w, 401)
		return
	}
	access, err := r.Cookie(accessCookie)
	if err != nil || !accountCookieToken(access.Value) {
		accountError(w, 401)
		return
	}
	if !h.budget(w, "identity") {
		return
	}
	identity, err := h.verifier.Verify(r.Context(), id.Value)
	if err != nil {
		accountError(w, 401)
		return
	}
	profile, err := h.userInfo(r.Context(), access.Value, identity.Subject)
	if err != nil {
		if errors.Is(err, errAccountProviderUnavailable) {
			accountError(w, 503)
			return
		}
		accountError(w, 401)
		return
	}
	accountJSON(w, 200, profile)
}
func (h *accountHandler) userInfo(ctx context.Context, access, subject string) (accountIdentity, error) {
	fail := errors.New("iam: account identity unavailable")
	req, err := http.NewRequestWithContext(ctx, "GET", accountHosted+"/oauth2/userInfo", nil)
	if err != nil {
		return accountIdentity{}, fail
	}
	req.Header.Set("Authorization", "Bearer "+access)
	response, err := h.client.Do(req)
	if err != nil {
		return accountIdentity{}, errAccountProviderUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != 200 && response.StatusCode != 401 && response.StatusCode != 403 {
		return accountIdentity{}, errAccountProviderUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 16385))
	if err != nil || response.StatusCode != 200 || len(raw) > 16384 {
		return accountIdentity{}, fail
	}
	// These are display attributes, not verified contact or hospital authority.
	var p struct {
		Subject string `json:"sub"`
		Email   string `json:"email"`
		Name    string `json:"name"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Subject != subject {
		return accountIdentity{}, fail
	}
	email, err := mail.ParseAddress(p.Email)
	if err != nil || email.Address != p.Email || email.Name != "" || len(p.Email) > 320 || len(p.Name) > 240 {
		return accountIdentity{}, fail
	}
	return accountIdentity{Email: p.Email, Name: p.Name}, nil
}
func (h *accountHandler) signOutAccount(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != accountOrigin || (r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
		accountError(w, 403)
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength > 0 {
		accountError(w, 400)
		return
	}
	if !h.budget(w, "sign-out") {
		return
	}
	for _, name := range []string{identityCookie, accessCookie} {
		expireAccountCookie(w, name)
	}
	if token, err := r.Cookie(refreshCookie); err == nil && accountCookieToken(token.Value) {
		body := url.Values{"token": {token.Value}, "client_id": {accountClientID}}
		req, err := http.NewRequestWithContext(r.Context(), "POST", accountHosted+"/oauth2/revoke", strings.NewReader(body.Encode()))
		if err != nil {
			accountJSON(w, 503, map[string]any{"error": map[string]string{"code": "account_signout_incomplete", "message": "You are signed out on this device. Try again to finish signing out."}})
			return
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response, err := h.client.Do(req)
		if err != nil {
			accountJSON(w, 503, map[string]any{"error": map[string]string{"code": "account_signout_incomplete", "message": "You are signed out on this device. Try again to finish signing out."}})
			return
		}
		_ = response.Body.Close()
		if response.StatusCode != 200 && response.StatusCode != 204 {
			accountJSON(w, 503, map[string]any{"error": map[string]string{"code": "account_signout_incomplete", "message": "You are signed out on this device. Try again to finish signing out."}})
			return
		}
	}
	expireAccountCookie(w, refreshCookie)
	target := accountHosted + "/logout?" + url.Values{"client_id": {accountClientID}, "logout_uri": {accountOrigin + "/login"}}.Encode()
	accountJSON(w, 200, map[string]string{"redirect": target})
}
func accountCookieToken(value string) bool {
	return len(value) > 0 && len(value)+len(refreshCookie)+1 <= oidchandshake.MaxCookieBytes && accountTokenPattern.MatchString(value)
}
func expireAccountCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}
func accountJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func accountError(w http.ResponseWriter, status int) {
	code := "unavailable"
	if status == 401 {
		code = "unauthenticated"
	}
	if status == 403 {
		code = "forbidden"
	}
	if status == 404 {
		code = "not_found"
	}
	if status == 400 {
		code = "invalid_request"
	}
	if status == 429 {
		code = "rate_limited"
	}
	accountJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": "This request could not be completed."}})
}
