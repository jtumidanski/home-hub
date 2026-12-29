package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
)

var _ MembershipChecker = (*HTTPChecker)(nil)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func checkServer(t *testing.T, h http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &requests
}

func TestHTTPChecker_Allowed(t *testing.T) {
	userID, tenantID, householdID := uuid.New(), uuid.New(), uuid.New()

	cases := []struct {
		name          string
		tenant        uuid.UUID
		household     uuid.UUID
		respHousehold *uuid.UUID
		wantQuery     map[string]string
		wantHousehold uuid.UUID
	}{
		{
			name: "both ids", tenant: tenantID, household: householdID, respHousehold: &householdID,
			wantQuery:     map[string]string{"user_id": userID.String(), "tenant_id": tenantID.String(), "household_id": householdID.String()},
			wantHousehold: householdID,
		},
		{
			name: "tenant only", tenant: tenantID,
			wantQuery: map[string]string{"user_id": userID.String(), "tenant_id": tenantID.String()},
		},
		{
			name: "household only", household: householdID, respHousehold: &householdID,
			wantQuery:     map[string]string{"user_id": userID.String(), "household_id": householdID.String()},
			wantHousehold: householdID,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := checkServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != MembershipCheckPath {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer tok" {
					t.Errorf("Authorization = %q", got)
				}
				q := r.URL.Query()
				if len(q) != len(tc.wantQuery) {
					t.Errorf("query = %v, want %v", q, tc.wantQuery)
				}
				for k, v := range tc.wantQuery {
					if q.Get(k) != v {
						t.Errorf("query %s = %q, want %q", k, q.Get(k), v)
					}
				}
				_ = json.NewEncoder(w).Encode(CheckResponse{Allowed: true, TenantID: tenantID, HouseholdID: tc.respHousehold, Role: "owner"})
			})

			got, err := NewHTTPChecker(srv.URL, "tok").Check(context.Background(), userID, tc.tenant, tc.household)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			want := Access{Allowed: true, TenantID: tenantID, HouseholdID: tc.wantHousehold, Role: "owner"}
			if got != want {
				t.Fatalf("access = %+v, want %+v", got, want)
			}
		})
	}
}

func TestHTTPChecker_DeniedIsNotAnError(t *testing.T) {
	srv, _ := checkServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(CheckResponse{Allowed: false})
	})

	got, err := NewHTTPChecker(srv.URL, "tok").Check(context.Background(), uuid.New(), uuid.New(), uuid.Nil)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if got.Allowed {
		t.Fatalf("access = %+v, want denied", got)
	}
}

func TestHTTPChecker_NonOKIsError(t *testing.T) {
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(`{"allowed":true}`))
		}
	}
	cases := map[string]http.HandlerFunc{
		"401": status(http.StatusUnauthorized),
		"404": status(http.StatusNotFound),
		"500": status(http.StatusInternalServerError),
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		},
		"html body": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>secret-page</html>"))
		},
	}

	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			srv, requests := checkServer(t, h)

			got, err := NewHTTPChecker(srv.URL, "tok").Check(context.Background(), uuid.New(), uuid.New(), uuid.Nil)
			if err == nil {
				t.Fatalf("Check = %+v, want error", got)
			}
			if got.Allowed {
				t.Fatalf("access = %+v, want not allowed", got)
			}
			if strings.Contains(err.Error(), "secret-page") {
				t.Fatalf("error includes response body: %v", err)
			}
			if n := requests.Load(); n != 1 {
				t.Fatalf("requests = %d, want 1", n)
			}
		})
	}
}

func TestHTTPChecker_RetriesConnectionErrorOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		failures int
		wantErr  bool
	}{
		"fails once":   {failures: 1},
		"always fails": {failures: 100, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			attempts := 0
			c := NewHTTPChecker("http://account.invalid", "tok")
			c.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				attempts++
				if attempts <= tc.failures {
					return nil, errors.New("connection refused")
				}
				return jsonResponse(`{"allowed":true}`), nil
			})

			got, err := c.Check(context.Background(), uuid.New(), uuid.New(), uuid.Nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got.Allowed == tc.wantErr {
				t.Fatalf("access = %+v", got)
			}
			if attempts != 2 {
				t.Fatalf("attempts = %d, want 2", attempts)
			}
		})
	}
}

func TestHTTPChecker_CancelledContextIsNotRetried(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	c := NewHTTPChecker("http://account.invalid", "tok")
	c.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		attempts++
		cancel()
		return nil, r.Context().Err()
	})

	_, err := c.Check(ctx, uuid.New(), uuid.New(), uuid.Nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

func TestHTTPChecker_Timeout(t *testing.T) {
	srv, requests := checkServer(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	})

	start := time.Now()
	_, err := NewHTTPChecker(srv.URL, "tok").Check(context.Background(), uuid.New(), uuid.New(), uuid.Nil)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("want error")
	}
	if elapsed >= 1200*time.Millisecond {
		t.Fatalf("elapsed = %s", elapsed)
	}
	if n := requests.Load(); n != 1 {
		t.Fatalf("requests = %d, want 1", n)
	}
}

func TestHTTPChecker_ErrorOmitsToken(t *testing.T) {
	const token = "s3cret-internal-token"
	srv, _ := checkServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(r.Header.Get("Authorization")))
	})
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	echo, _ := checkServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.Header.Get("Authorization")))
	})

	for name, c := range map[string]*HTTPChecker{
		"status":           NewHTTPChecker(srv.URL, token),
		"undecodable body": NewHTTPChecker(echo.URL, token),
		"connection":       NewHTTPChecker(closed.URL, token),
		"bad base url":     NewHTTPChecker("http://bad host", token),
		"bad header value": NewHTTPChecker(srv.URL, token+"\n"),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := c.Check(context.Background(), uuid.New(), uuid.New(), uuid.Nil)
			if err == nil {
				t.Fatal("want error")
			}
			if strings.Contains(err.Error(), token) {
				t.Fatalf("error includes token: %v", err)
			}
		})
	}
}

func TestWaitReady(t *testing.T) {
	t.Run("ready on the first decodable 200", func(t *testing.T) {
		var probes atomic.Int32
		srv, requests := checkServer(t, func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if _, err := uuid.Parse(q.Get("user_id")); err != nil {
				t.Errorf("user_id = %q", q.Get("user_id"))
			}
			if _, err := uuid.Parse(q.Get("tenant_id")); err != nil {
				t.Errorf("tenant_id = %q", q.Get("tenant_id"))
			}
			switch probes.Add(1) {
			case 1:
				w.WriteHeader(http.StatusNotFound)
			case 2:
				w.WriteHeader(http.StatusUnauthorized)
			default:
				_ = json.NewEncoder(w).Encode(CheckResponse{Allowed: false})
			}
		})
		c := NewHTTPChecker(srv.URL, "tok")
		c.probeInterval = time.Millisecond
		l, hook := logtest.NewNullLogger()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.WaitReady(ctx, l); err != nil {
			t.Fatalf("WaitReady: %v", err)
		}
		if n := requests.Load(); n != 3 {
			t.Fatalf("probes = %d, want 3", n)
		}
		if n := len(hook.AllEntries()); n != 1 {
			t.Fatalf("log entries = %d, want 1", n)
		}
	})

	t.Run("warns on the first and every tenth failure", func(t *testing.T) {
		var probes atomic.Int32
		srv, _ := checkServer(t, func(w http.ResponseWriter, _ *http.Request) {
			if probes.Add(1) <= 21 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(CheckResponse{})
		})
		c := NewHTTPChecker(srv.URL, "tok")
		c.probeInterval = time.Millisecond
		l, hook := logtest.NewNullLogger()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.WaitReady(ctx, l); err != nil {
			t.Fatalf("WaitReady: %v", err)
		}
		entries := hook.AllEntries()
		if len(entries) != 3 {
			t.Fatalf("log entries = %d, want 3 (failures 1, 10, 20)", len(entries))
		}
		for _, e := range entries {
			if e.Level != logrus.WarnLevel {
				t.Fatalf("level = %s, want warning", e.Level)
			}
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		srv, _ := checkServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})
		c := NewHTTPChecker(srv.URL, "tok")
		l, _ := logtest.NewNullLogger()

		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		if err := c.WaitReady(ctx, l); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want context.DeadlineExceeded", err)
		}

		cancelled, stop := context.WithCancel(context.Background())
		stop()
		if err := c.WaitReady(cancelled, l); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	})
}
