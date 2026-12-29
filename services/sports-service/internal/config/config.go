package config

import "os"

type Config struct {
	Port               string
	JWKSURL            string
	NFLProviderBaseURL string
	AccountServiceURL  string
	InternalToken      string
}

func Load() Config {
	return Config{
		Port:               envOrDefault("PORT", "8080"),
		JWKSURL:            envOrDefault("JWKS_URL", "http://auth-service:8080/api/v1/auth/.well-known/jwks.json"),
		NFLProviderBaseURL: envOrDefault("NFL_PROVIDER_BASE_URL", "https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard"),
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
