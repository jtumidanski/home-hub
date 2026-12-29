package config

import "testing"

func TestLoad_AccountServiceURL(t *testing.T) {
	t.Setenv("ACCOUNT_SERVICE_URL", "")
	t.Setenv("ACCOUNT_BASE_URL", "http://old")
	if got := Load().AccountServiceURL; got != "http://account-service:8080" {
		t.Errorf("default = %q, want the old variable ignored", got)
	}

	t.Setenv("ACCOUNT_SERVICE_URL", "http://new")
	if got := Load().AccountServiceURL; got != "http://new" {
		t.Errorf("override = %q", got)
	}
}
