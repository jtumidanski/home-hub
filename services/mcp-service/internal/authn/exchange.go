package authn

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	exchangePath = "/internal/api-keys/exchange"
	// exchangeTimeout covers auth-service's own one second membership limit.
	exchangeTimeout     = 2 * time.Second
	maxExchangeResponse = 64 << 10
)

var (
	// ErrUnauthorized means auth-service refused the key.
	ErrUnauthorized = errors.New("api key refused")
	// ErrUnavailable means the key could not be checked, so access is denied.
	ErrUnavailable = errors.New("api key exchange unavailable")
)

// Exchanger turns an API key into a principal. It returns ErrUnauthorized or
// ErrUnavailable, possibly wrapped.
type Exchanger interface {
	Exchange(ctx context.Context, key string) (Principal, error)
}

type exchangeRequest struct {
	Key string `json:"key"`
}

type exchangeResponse struct {
	Token        string     `json:"token"`
	KeyID        uuid.UUID  `json:"key_id"`
	UserID       uuid.UUID  `json:"user_id"`
	TenantID     uuid.UUID  `json:"tenant_id"`
	HouseholdID  uuid.UUID  `json:"household_id"`
	AccessLevel  string     `json:"access_level"`
	KeyExpiresAt *time.Time `json:"key_expires_at"`
}

// HTTPExchanger is an Exchanger that asks auth-service. It caches nothing and
// never retries.
type HTTPExchanger struct {
	url     string
	token   string
	client  *http.Client
	timeout time.Duration
}

// NewHTTPExchanger returns an exchanger for the auth-service at baseURL,
// authenticating with the internal service token.
func NewHTTPExchanger(baseURL, internalToken string) *HTTPExchanger {
	return &HTTPExchanger{
		url:   strings.TrimRight(baseURL, "/") + exchangePath,
		token: internalToken,
		client: &http.Client{
			Transport: &http.Transport{
				MaxIdleConnsPerHost: 32,
				IdleConnTimeout:     90 * time.Second,
			},
			// A followed 307 or 308 would send the key somewhere else.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		timeout: exchangeTimeout,
	}
}

// Exchange implements Exchanger.
func (e *HTTPExchanger) Exchange(ctx context.Context, key string) (Principal, error) {
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	body, err := json.Marshal(exchangeRequest{Key: key})
	if err != nil {
		return Principal{}, unavailable(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url, bytes.NewReader(body))
	if err != nil {
		return Principal{}, unavailable(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.token)

	resp, err := e.client.Do(req)
	if err != nil {
		return Principal{}, unavailable(err)
	}
	defer func() {
		// Drain so the connection returns to the pool.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		_ = resp.Body.Close()
	}()

	switch resp.StatusCode {
	case http.StatusOK:
		return readPrincipal(resp.Body)
	case http.StatusUnauthorized:
		return Principal{}, ErrUnauthorized
	default:
		return Principal{}, unavailable(fmt.Errorf("unexpected status %d", resp.StatusCode))
	}
}

// readPrincipal decodes a 200 and refuses one that is incomplete.
func readPrincipal(r io.Reader) (Principal, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxExchangeResponse+1))
	if err != nil {
		return Principal{}, unavailable(err)
	}
	if len(raw) > maxExchangeResponse {
		return Principal{}, unavailable(errors.New("response body too large"))
	}
	var res exchangeResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		// The decode error can quote the body, so it is not wrapped.
		return Principal{}, unavailable(errors.New("undecodable response body"))
	}
	if res.Token == "" || res.KeyID == uuid.Nil || res.UserID == uuid.Nil ||
		res.TenantID == uuid.Nil || res.HouseholdID == uuid.Nil ||
		(res.AccessLevel != accessRead && res.AccessLevel != accessReadWrite) {
		return Principal{}, unavailable(errors.New("incomplete response"))
	}
	return Principal{
		Token:        res.Token,
		KeyID:        res.KeyID,
		UserID:       res.UserID,
		TenantID:     res.TenantID,
		HouseholdID:  res.HouseholdID,
		AccessLevel:  res.AccessLevel,
		KeyExpiresAt: res.KeyExpiresAt,
	}, nil
}

func unavailable(cause error) error {
	return fmt.Errorf("%w: %w", ErrUnavailable, cause)
}
