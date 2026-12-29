package config

import (
	"reflect"
	"testing"
)

var envNames = []string{
	"PORT", "INTERNAL_SERVICE_TOKEN", "AUTH_SERVICE_URL", "ACCOUNT_SERVICE_URL",
	"RECIPE_SERVICE_URL", "CATEGORY_SERVICE_URL", "SHOPPING_SERVICE_URL", "MCP_ALLOWED_ORIGINS",
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range envNames {
		t.Setenv(name, "")
	}
}

func TestLoadRequiresInternalToken(t *testing.T) {
	clearEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("expected an error for an empty INTERNAL_SERVICE_TOKEN")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)
	t.Setenv("INTERNAL_SERVICE_TOKEN", "secret")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Port:               "8080",
		InternalToken:      "secret",
		AuthServiceURL:     "http://auth-service:8080",
		AccountServiceURL:  "http://account-service:8080",
		RecipeServiceURL:   "http://recipe-service:8080",
		CategoryServiceURL: "http://category-service:8080",
		ShoppingServiceURL: "http://shopping-service:8080",
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	clearEnv(t)
	t.Setenv("INTERNAL_SERVICE_TOKEN", "secret")
	t.Setenv("PORT", "9000")
	t.Setenv("AUTH_SERVICE_URL", "http://auth")
	t.Setenv("ACCOUNT_SERVICE_URL", "http://account")
	t.Setenv("RECIPE_SERVICE_URL", "http://recipe")
	t.Setenv("CATEGORY_SERVICE_URL", "http://category")
	t.Setenv("SHOPPING_SERVICE_URL", "http://shopping")
	t.Setenv("MCP_ALLOWED_ORIGINS", " https://a.example , ,https://b.example:8443,")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Port:               "9000",
		InternalToken:      "secret",
		AuthServiceURL:     "http://auth",
		AccountServiceURL:  "http://account",
		RecipeServiceURL:   "http://recipe",
		CategoryServiceURL: "http://category",
		ShoppingServiceURL: "http://shopping",
		AllowedOrigins:     []string{"https://a.example", "https://b.example:8443"},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
}
