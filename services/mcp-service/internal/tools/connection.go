package tools

import (
	"context"
	"net/url"
	"time"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
)

type noInput struct{}

type connectionResult struct {
	HouseholdName string `json:"household_name"`
	AccessLevel   string `json:"access_level"`
	KeyExpiresAt  string `json:"key_expires_at,omitempty"`
}

func connectionTools() []Def {
	return []Def{
		define(Def{
			Name: "get_connection",
			Description: "Returns the household this API key acts for (household_name), whether the key can only read " +
				"or also write (access_level), and when the key expires (key_expires_at, absent if it never does).",
		}, getConnection, nil),
	}
}

func getConnection(ctx context.Context, d Deps, _ noInput) (any, error) {
	// The wrapper refused a call without a principal.
	principal, _ := authn.FromContext(ctx)
	household, err := getOne(ctx, d, d.URLs.Account+"/api/v1/households/"+url.PathEscape(principal.HouseholdID.String()))
	if err != nil {
		return nil, err
	}
	object, _ := household.(map[string]any)
	name, ok := object["name"].(string)
	if !ok {
		return nil, errBadPayload
	}
	out := connectionResult{HouseholdName: name, AccessLevel: principal.AccessLevel}
	if principal.KeyExpiresAt != nil {
		out.KeyExpiresAt = principal.KeyExpiresAt.UTC().Format(time.RFC3339)
	}
	return out, nil
}
