package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

// MembershipCheckPath is account-service's internal membership endpoint.
const MembershipCheckPath = "/internal/memberships/check"

const (
	checkAttemptTimeout = 500 * time.Millisecond
	checkOverallTimeout = time.Second
	checkAttempts       = 2
	readyProbeInterval  = time.Second
)

// CheckResponse is the body of a 200 from MembershipCheckPath. A denial is a
// 200 with Allowed false.
type CheckResponse struct {
	Allowed     bool       `json:"allowed"`
	TenantID    uuid.UUID  `json:"tenant_id"`
	HouseholdID *uuid.UUID `json:"household_id"`
	Role        string     `json:"role"`
}

// HTTPChecker is a MembershipChecker that asks account-service. It caches
// nothing: every Check is a request.
type HTTPChecker struct {
	baseURL       string
	token         string
	client        *http.Client
	probeInterval time.Duration
}

// NewHTTPChecker returns a checker for the account-service at baseURL,
// authenticating with the internal service token.
func NewHTTPChecker(baseURL, token string) *HTTPChecker {
	return &HTTPChecker{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		client: &http.Client{
			Transport: &http.Transport{
				MaxIdleConnsPerHost: 32,
				IdleConnTimeout:     90 * time.Second,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		probeInterval: readyProbeInterval,
	}
}

// connectionError marks an attempt that got no response for a reason other
// than a timeout or cancellation, which is the only retryable failure.
type connectionError struct{ err error }

func (e connectionError) Error() string { return e.err.Error() }
func (e connectionError) Unwrap() error { return e.err }

// Check implements MembershipChecker. A denial is not an error.
func (c *HTTPChecker) Check(ctx context.Context, userID, tenantID, householdID uuid.UUID) (Access, error) {
	ctx, cancel := context.WithTimeout(ctx, checkOverallTimeout)
	defer cancel()

	q := url.Values{"user_id": {userID.String()}}
	if tenantID != uuid.Nil {
		q.Set("tenant_id", tenantID.String())
	}
	if householdID != uuid.Nil {
		q.Set("household_id", householdID.String())
	}
	target := c.baseURL + MembershipCheckPath + "?" + q.Encode()

	var err error
	for attempt := 0; attempt < checkAttempts; attempt++ {
		var access Access
		access, err = c.attempt(ctx, target)
		if err == nil {
			return access, nil
		}
		var connErr connectionError
		if !errors.As(err, &connErr) || ctx.Err() != nil {
			break
		}
	}
	return Access{}, fmt.Errorf("membership check: %w", err)
}

func (c *HTTPChecker) attempt(ctx context.Context, target string) (Access, error) {
	ctx, cancel := context.WithTimeout(ctx, checkAttemptTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return Access{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.client.Do(req)
	if err != nil {
		if isTimeoutOrCancel(err) {
			return Access{}, err
		}
		return Access{}, connectionError{err}
	}
	defer func() {
		// Drain so the connection returns to the pool.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return Access{}, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	var body CheckResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		if isTimeoutOrCancel(err) {
			return Access{}, err
		}
		// The decode error can quote the body, so it is not wrapped.
		return Access{}, errors.New("undecodable response body")
	}

	access := Access{Allowed: body.Allowed, TenantID: body.TenantID, Role: body.Role}
	if body.HouseholdID != nil {
		access.HouseholdID = *body.HouseholdID
	}
	return access, nil
}

func isTimeoutOrCancel(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// WaitReady blocks until the membership endpoint answers a probe with a
// decodable 200, or ctx ends. The probe names random IDs, so the expected
// answer is a denial.
func (c *HTTPChecker) WaitReady(ctx context.Context, l *logrus.Logger) error {
	for failures := 1; ; failures++ {
		_, err := c.Check(ctx, uuid.New(), uuid.New(), uuid.Nil)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if failures == 1 || failures%10 == 0 {
			l.WithError(err).WithField("failures", failures).Warn("membership check not ready")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.probeInterval):
		}
	}
}
