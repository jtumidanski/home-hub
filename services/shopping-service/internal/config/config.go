package config

import (
	"os"

	"github.com/jtumidanski/home-hub/shared/go/database"
)

type Config struct {
	DB                 database.Config
	Port               string
	JWKSURL            string
	CategoryServiceURL string
	RecipeServiceURL   string
	AccountServiceURL  string
	InternalToken      string
}

func Load() Config {
	return Config{
		DB: database.Config{
			Host:     envOrDefault("DB_HOST", "postgres.home"),
			Port:     envOrDefault("DB_PORT", "5432"),
			User:     envOrDefault("DB_USER", "home_hub"),
			Password: envOrDefault("DB_PASSWORD", ""),
			DBName:   envOrDefault("DB_NAME", "home_hub"),
			Schema:   "shopping",
		},
		Port:               envOrDefault("PORT", "8080"),
		JWKSURL:            envOrDefault("JWKS_URL", "http://auth-service:8080/api/v1/auth/.well-known/jwks.json"),
		CategoryServiceURL: envOrDefault("CATEGORY_SERVICE_URL", "http://category-service:8080"),
		RecipeServiceURL:   envOrDefault("RECIPE_SERVICE_URL", "http://recipe-service:8080"),
		AccountServiceURL:  envOrDefault("ACCOUNT_SERVICE_URL", "http://account-service:8080"),
		InternalToken:      os.Getenv("INTERNAL_SERVICE_TOKEN"),
	}
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
