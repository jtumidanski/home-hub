package espn

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/sports-service/internal/scoreboard"
)

const userAgent = "home-hub/1.0"

// Client fetches and normalizes ESPN scoreboards.
type Client struct {
	baseURL string
	hc      *http.Client
	l       logrus.FieldLogger
}

var _ scoreboard.Provider = (*Client)(nil)

// NewClient returns a Client. A nil hc yields a client with a 5s timeout.
func NewClient(baseURL string, hc *http.Client, l logrus.FieldLogger) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Second}
	}
	return &Client{baseURL: baseURL, hc: hc, l: l}
}

// Current returns the scoreboard for ESPN's current week.
func (c *Client) Current(ctx context.Context) (scoreboard.Scoreboard, error) {
	r, err := c.fetch(ctx, nil)
	if err != nil {
		return scoreboard.Scoreboard{}, err
	}
	return c.build(r)
}

// Week returns the scoreboard for ref, or ErrWeekNotFound when ESPN does not
// echo that week or its calendar does not contain it.
func (c *Client) Week(ctx context.Context, ref scoreboard.WeekRef) (scoreboard.Scoreboard, error) {
	q := url.Values{}
	q.Set("seasontype", strconv.Itoa(ref.SeasonType))
	q.Set("week", strconv.Itoa(ref.Week))
	q.Set("dates", strconv.Itoa(ref.Season))
	r, err := c.fetch(ctx, q)
	if err != nil {
		return scoreboard.Scoreboard{}, err
	}
	if r.Season.Year != ref.Season || r.Season.Type != ref.SeasonType || r.Week.Number != ref.Week {
		return scoreboard.Scoreboard{}, scoreboard.ErrWeekNotFound
	}
	if len(r.Leagues) == 0 {
		return scoreboard.Scoreboard{}, scoreboard.ErrWeekNotFound
	}
	found := false
	for _, w := range flattenCalendar(r.Season.Year, r.Leagues[0].Calendar) {
		if w.Ref == ref {
			found = true
			break
		}
	}
	if !found {
		return scoreboard.Scoreboard{}, scoreboard.ErrWeekNotFound
	}
	return c.build(r)
}

func (c *Client) build(r scoreboardResponse) (scoreboard.Scoreboard, error) {
	sb, err := normalize(c.l, r)
	if err != nil {
		return scoreboard.Scoreboard{}, fmt.Errorf("%w: normalize: %v", scoreboard.ErrUpstream, err)
	}
	return sb, nil
}

func (c *Client) fetch(ctx context.Context, q url.Values) (scoreboardResponse, error) {
	var r scoreboardResponse
	u := c.baseURL
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return r, fmt.Errorf("%w: build request: %v", scoreboard.ErrUpstream, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return r, fmt.Errorf("%w: request: %v", scoreboard.ErrUpstream, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return r, fmt.Errorf("%w: status %d", scoreboard.ErrUpstream, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return r, fmt.Errorf("%w: decode: %v", scoreboard.ErrUpstream, err)
	}
	return r, nil
}
