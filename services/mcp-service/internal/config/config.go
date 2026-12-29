// Package config reads mcp-service's environment.
package config

import (
	"errors"
	"os"
	"strings"
)

type Config struct {
	Port               string
	InternalToken      string
	AuthServiceURL     string
	AccountServiceURL  string
	RecipeServiceURL   string
	CategoryServiceURL string
	ShoppingServiceURL string
	AllowedOrigins     []string
}

// Load reads the configuration. INTERNAL_SERVICE_TOKEN is required.
func Load() (Config, error) {
	cfg := Config{
		Port:               envOrDefault("PORT", "8080"),
		InternalToken:      os.Getenv("INTERNAL_SERVICE_TOKEN"),
		AuthServiceURL:     envOrDefault("AUTH_SERVICE_URL", "http://auth-service:8080"),
		AccountServiceURL:  envOrDefault("ACCOUNT_SERVICE_URL", "http://account-service:8080"),
		RecipeServiceURL:   envOrDefault("RECIPE_SERVICE_URL", "http://recipe-service:8080"),
		CategoryServiceURL: envOrDefault("CATEGORY_SERVICE_URL", "http://category-service:8080"),
		ShoppingServiceURL: envOrDefault("SHOPPING_SERVICE_URL", "http://shopping-service:8080"),
		AllowedOrigins:     list(os.Getenv("MCP_ALLOWED_ORIGINS")),
	}
	if cfg.InternalToken == "" {
		return Config{}, errors.New("INTERNAL_SERVICE_TOKEN is required")
	}
	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// list splits a comma-separated value, trimming entries and dropping empty ones.
func list(v string) []string {
	var out []string
	for _, entry := range strings.Split(v, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			out = append(out, entry)
		}
	}
	return out
}
