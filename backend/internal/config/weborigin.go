package config

import (
	"fmt"
	"net/url"
)

const (
	webOriginProd = "https://helivanta.app"
	// webOriginDevDefault is the main dev shell (make dev-web, e2e ingress).
	webOriginDevDefault = "http://helivanta.localhost:4301"
)

// ValidatedWebOrigin returns the browser origin the server-side OIDC
// handshake builds its redirect_uri from (#915 spec D1).
//
// It comes from HELIVANTA_WEB_ORIGIN, never from the request's Host header,
// which a caller chooses: a redirect_uri built from it would send the
// authorization code wherever the request said.
func (c Config) ValidatedWebOrigin() (string, error) {
	if !c.IsDev() {
		// Fail closed outside dev: one exact value, never parsed or
		// normalised, so there is no near-miss for a typo to land on.
		if c.WebOrigin != webOriginProd {
			return "", fmt.Errorf("HELIVANTA_WEB_ORIGIN must be exactly %q in this environment, got %q", webOriginProd, c.WebOrigin)
		}
		return webOriginProd, nil
	}
	if c.WebOrigin == "" {
		return webOriginDevDefault, nil
	}
	// Dev fixtures run the shell on several ports and an overridable host
	// (HELIVANTA_WEB_HOST), so dev accepts any bare origin.
	u, err := url.Parse(c.WebOrigin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.Opaque != "" {
		return "", fmt.Errorf("HELIVANTA_WEB_ORIGIN must be a bare http(s) origin, got %q", c.WebOrigin)
	}
	return c.WebOrigin, nil
}
