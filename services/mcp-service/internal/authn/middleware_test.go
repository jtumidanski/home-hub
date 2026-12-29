package authn

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

type stubExchanger struct {
	principal Principal
	err       error
	keys      []string
}

func (s *stubExchanger) Exchange(_ context.Context, key string) (Principal, error) {
	s.keys = append(s.keys, key)
	if s.err != nil {
		return Principal{}, s.err
	}
	return s.principal, nil
}

func testPrincipal() Principal {
	return Principal{
		Token:       testJWT,
		KeyID:       uuid.New(),
		UserID:      uuid.New(),
		TenantID:    uuid.New(),
		HouseholdID: uuid.New(),
		AccessLevel: "read",
	}
}

const allowedOrigin = "https://claude.example"

type outcome struct {
	rec     *httptest.ResponseRecorder
	logs    string
	reached *Principal
}

func serve(t *testing.T, ex Exchanger, mutate func(*http.Request)) outcome {
	t.Helper()
	var logs bytes.Buffer
	l := logrus.New()
	l.SetOutput(&logs)
	l.SetFormatter(&logrus.JSONFormatter{})
	l.SetLevel(logrus.TraceLevel)

	var o outcome
	h := Middleware(l, ex, []string{allowedOrigin})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := FromContext(r.Context()); ok {
			o.reached = &p
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	mutate(req)
	o.rec = httptest.NewRecorder()
	h.ServeHTTP(o.rec, req)
	o.logs = logs.String()

	response := o.rec.Body.String() + fmt.Sprint(o.rec.Header())
	assertNoSecrets(t, response)
	assertNoSecrets(t, o.logs)
	return o
}

func bearer(value string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", value) }
}

func assertPlainError(t *testing.T, o outcome, status int) {
	t.Helper()
	if o.rec.Code != status {
		t.Fatalf("status = %d, want %d", o.rec.Code, status)
	}
	if o.reached != nil {
		t.Fatal("next handler was reached")
	}
	if got := o.rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("content type = %q", got)
	}
	if got := o.rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("cache control = %q", got)
	}
	if !json.Valid(o.rec.Body.Bytes()) {
		t.Errorf("body = %q", o.rec.Body)
	}
	if !strings.Contains(o.logs, `"reason":`) {
		t.Errorf("rejection logged without a reason: %q", o.logs)
	}
}

func TestMiddlewareOrigin(t *testing.T) {
	t.Run("absent passes", func(t *testing.T) {
		ex := &stubExchanger{principal: testPrincipal()}
		o := serve(t, ex, bearer("Bearer "+testKey))
		if o.rec.Code != http.StatusOK || len(ex.keys) != 1 || o.reached == nil || *o.reached != ex.principal {
			t.Fatalf("status = %d, calls = %d, principal = %v", o.rec.Code, len(ex.keys), o.reached)
		}
	})
	t.Run("listed passes", func(t *testing.T) {
		ex := &stubExchanger{principal: testPrincipal()}
		o := serve(t, ex, func(r *http.Request) {
			bearer("Bearer " + testKey)(r)
			r.Header.Set("Origin", allowedOrigin)
		})
		if o.rec.Code != http.StatusOK || len(ex.keys) != 1 {
			t.Fatalf("status = %d, calls = %d", o.rec.Code, len(ex.keys))
		}
	})
	for name, origins := range map[string][]string{
		"unlisted":            {"https://evil.example"},
		"prefix":              {allowedOrigin + ".evil.example"},
		"trailing slash":      {allowedOrigin + "/"},
		"different case":      {strings.ToUpper(allowedOrigin)},
		"null":                {"null"},
		"empty":               {""},
		"listed then another": {allowedOrigin, "https://evil.example"},
	} {
		t.Run(name, func(t *testing.T) {
			ex := &stubExchanger{principal: testPrincipal()}
			o := serve(t, ex, func(r *http.Request) {
				bearer("Bearer " + testKey)(r)
				r.Header["Origin"] = origins
			})
			assertPlainError(t, o, http.StatusForbidden)
			if len(ex.keys) != 0 {
				t.Fatal("exchanger was called")
			}
		})
	}
}

func TestMiddlewareStarIsNotAWildcard(t *testing.T) {
	ex := &stubExchanger{principal: testPrincipal()}
	h := Middleware(discardLogger(), ex, []string{"*"})(http.NotFoundHandler())
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Origin", allowedOrigin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}

func discardLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return l
}

func TestMiddlewareRejectsWithoutExchanging(t *testing.T) {
	cases := map[string]func(*http.Request){
		"missing header": func(*http.Request) {},
		"basic":          bearer("Basic dXNlcjpwYXNz"),
		"basic with key": bearer("Basic " + testKey),
		"not a key":      bearer("Bearer nope"),
		"bare key":       bearer(testKey),
		"upper hex":      bearer("Bearer hh_" + strings.Repeat("A", 64)),
		"short key":      bearer("Bearer " + testKey[:len(testKey)-1]),
		"long key":       bearer("Bearer " + testKey + "0"),
		"two spaces":     bearer("Bearer  " + testKey),
		"two headers": func(r *http.Request) {
			r.Header.Add("Authorization", "Bearer "+testKey)
			r.Header.Add("Authorization", "Bearer "+testKey)
		},
		"query string": func(r *http.Request) {
			r.URL.RawQuery = "access_token=" + testKey + "&key=" + testKey
		},
		"cookie": func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: "access_token", Value: testKey})
		},
	}
	var bodies []string
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			ex := &stubExchanger{principal: testPrincipal()}
			o := serve(t, ex, mutate)
			assertPlainError(t, o, http.StatusUnauthorized)
			if got := o.rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q", got)
			}
			if len(ex.keys) != 0 {
				t.Fatal("exchanger was called")
			}
			bodies = append(bodies, o.rec.Body.String())
		})
	}
	refused := serve(t, &stubExchanger{err: ErrUnauthorized}, bearer("Bearer "+testKey))
	for _, body := range bodies {
		if body != refused.rec.Body.String() {
			t.Fatalf("401 bodies differ: %q and %q", body, refused.rec.Body)
		}
	}
}

func TestMiddlewareSchemeIsCaseInsensitive(t *testing.T) {
	ex := &stubExchanger{principal: testPrincipal()}
	o := serve(t, ex, bearer("bEARER "+testKey))

	if o.rec.Code != http.StatusOK || len(ex.keys) != 1 || ex.keys[0] != testKey {
		t.Fatalf("status = %d, keys = %d", o.rec.Code, len(ex.keys))
	}
}

func TestMiddlewareExchangeFailures(t *testing.T) {
	cases := map[string]struct {
		err    error
		status int
	}{
		"unauthorized": {ErrUnauthorized, http.StatusUnauthorized},
		"unavailable":  {fmt.Errorf("%w: dial refused", ErrUnavailable), http.StatusServiceUnavailable},
		"unknown":      {errors.New("unexpected"), http.StatusServiceUnavailable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ex := &stubExchanger{err: tc.err}
			o := serve(t, ex, bearer("Bearer "+testKey))
			assertPlainError(t, o, tc.status)
			if len(ex.keys) != 1 {
				t.Fatalf("calls = %d", len(ex.keys))
			}
			wantChallenge := ""
			if tc.status == http.StatusUnauthorized {
				wantChallenge = "Bearer"
			}
			if got := o.rec.Header().Get("WWW-Authenticate"); got != wantChallenge {
				t.Errorf("WWW-Authenticate = %q", got)
			}
		})
	}
}

func TestPrincipalNeverPrintsItsToken(t *testing.T) {
	p := testPrincipal()
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		for _, value := range []any{p, &p, []Principal{p}, struct{ P Principal }{p}} {
			if got := fmt.Sprintf(format, value); strings.Contains(got, testJWT) {
				t.Errorf("%s of %T leaks the token: %s", format, value, got)
			}
		}
		if got := fmt.Sprintf(format, p); !strings.Contains(got, p.KeyID.String()) {
			t.Errorf("%s omits the key ID: %s", format, got)
		}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	assertNoSecrets(t, string(raw))
}

func TestPrincipalCanWrite(t *testing.T) {
	for level, want := range map[string]bool{"read_write": true, "read": false, "": false, "write": false} {
		if got := (Principal{AccessLevel: level}).CanWrite(); got != want {
			t.Errorf("CanWrite(%q) = %v", level, got)
		}
	}
}

func TestContextRoundTrip(t *testing.T) {
	if _, ok := FromContext(context.Background()); ok {
		t.Fatal("principal in an empty context")
	}
	p := testPrincipal()
	got, ok := FromContext(WithPrincipal(context.Background(), p))
	if !ok || got != p {
		t.Fatalf("got %v, %v", got, ok)
	}
}

func TestMiddlewareDropsTheKeyAfterAuthentication(t *testing.T) {
	ex := &stubExchanger{principal: testPrincipal()}
	var inner http.Header
	var principal Principal
	h := Middleware(discardLogger(), ex, nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		inner = r.Header
		principal, _ = FromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+testKey)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(httptest.NewRecorder(), req)

	if inner == nil || principal != ex.principal {
		t.Fatalf("reached = %v, principal = %v", inner != nil, principal)
	}
	if len(inner.Values("Authorization")) != 0 {
		t.Error("inner handler sees the Authorization header")
	}
	if inner.Get("Content-Type") != "application/json" {
		t.Error("other headers were not passed on")
	}
	if len(req.Header.Values("Authorization")) != 1 {
		t.Error("the caller's request was modified")
	}
}
