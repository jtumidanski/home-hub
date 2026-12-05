package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("JWKS_URL", "")
	t.Setenv("NFL_PROVIDER_BASE_URL", "")
	c := Load()
	if c.Port != "8080" {
		t.Errorf("Port = %q", c.Port)
	}
	if c.JWKSURL != "http://auth-service:8080/api/v1/auth/.well-known/jwks.json" {
		t.Errorf("JWKSURL = %q", c.JWKSURL)
	}
	if c.NFLProviderBaseURL != "https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard" {
		t.Errorf("NFLProviderBaseURL = %q", c.NFLProviderBaseURL)
	}

	t.Setenv("NFL_PROVIDER_BASE_URL", "http://x")
	if got := Load().NFLProviderBaseURL; got != "http://x" {
		t.Errorf("override = %q", got)
	}
}
