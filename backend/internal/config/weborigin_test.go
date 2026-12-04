package config

import "testing"

func TestValidatedWebOrigin(t *testing.T) {
	cases := []struct {
		name, env, origin, want string
	}{
		{"prod exact", "production", "https://helivanta.app", "https://helivanta.app"},
		{"prod unset", "production", "", ""},
		{"prod trailing slash", "production", "https://helivanta.app/", ""},
		{"prod http", "production", "http://helivanta.app", ""},
		{"prod other host", "production", "https://evil.example", ""},
		{"prod dev value", "production", "http://helivanta.localhost:4301", ""},
		{"dev unset", "dev", "", "http://helivanta.localhost:4301"},
		{"dev fixture port", "dev", "http://helivanta.localhost:4399", "http://helivanta.localhost:4399"},
		{"dev path", "dev", "http://helivanta.localhost:4301/login", ""},
		{"dev query", "dev", "http://helivanta.localhost:4301?x=1", ""},
		{"dev userinfo", "dev", "http://a@helivanta.localhost:4301", ""},
		{"dev scheme", "dev", "javascript://helivanta.localhost", ""},
		{"dev no host", "dev", "http://", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Config{Env: tc.env, WebOrigin: tc.origin}.ValidatedWebOrigin()
			if (err != nil) != (tc.want == "") {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
