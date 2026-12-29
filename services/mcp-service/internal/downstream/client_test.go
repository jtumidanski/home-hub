package downstream

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/shared/go/logging"
)

// serve answers every request with status and body.
func serve(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func requestContext() context.Context {
	ctx := logging.WithField(context.Background(), "request_id", "req-42")
	return authn.WithPrincipal(ctx, authn.Principal{Token: "agent-jwt"})
}

func get(u string) Request { return Request{Method: http.MethodGet, URL: u} }

func wantError(t *testing.T, err error, status int, text string) {
	t.Helper()
	var de *Error
	if !errors.As(err, &de) {
		t.Fatalf("err = %v (%T), want *Error", err, err)
	}
	if de.Status != status || de.Error() != text {
		t.Fatalf("got %d %q, want %d %q", de.Status, de.Error(), status, text)
	}
}

const unavailable = "The service is unavailable. Request ID: req-42"

func TestDoFlattens(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"single resource": {
			`{"data":{"type":"recipes","id":"r1","attributes":{"title":"Soup","id":"other","servings":12345678901234567890}},"links":{"self":"x"}}`,
			`{"Data":{"id":"r1","servings":12345678901234567890,"title":"Soup"},"Meta":null}`,
		},
		"list with meta": {
			`{"data":[{"type":"recipes","id":"r1","attributes":{"title":"Soup"}}],"meta":{"total":1,"page":1,"pageSize":50}}`,
			`{"Data":[{"id":"r1","title":"Soup"}],"Meta":{"page":1,"pageSize":50,"total":1}}`,
		},
		"plain array": {
			`{"data":[{"recipeId":"r1","rawName":"egg","recipeName":"Soup"}]}`,
			`{"Data":[{"rawName":"egg","recipeId":"r1","recipeName":"Soup"}],"Meta":null}`,
		},
		"nested image": {
			`{"data":{"type":"recipes","id":"r1","attributes":{"image":{"fullUrl":"u"},"items":[{"image":null,"name":"a"}]}}}`,
			`{"Data":{"id":"r1","items":[{"name":"a"}]},"Meta":null}`,
		},
		"image in a plain array": {
			`{"data":[{"name":"a","image":"u"}]}`,
			`{"Data":[{"name":"a"}],"Meta":null}`,
		},
		"empty list": {`{"data":[]}`, `{"Data":[],"Meta":null}`},
		"meta only":  {`{"meta":{"reassigned":3}}`, `{"Data":null,"Meta":{"reassigned":3}}`},
		"empty body": {``, `{"Data":null,"Meta":null}`},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := New(nil).Do(requestContext(), get(serve(t, http.StatusOK, tc.body)))
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(res)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestDoSends(t *testing.T) {
	prior := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prior) })

	var seen *http.Request
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen, body = r, string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	ctx := trace.ContextWithSpanContext(requestContext(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled,
	}))

	for name, tc := range map[string]struct {
		req  Request
		body string
	}{
		"get": {Request{Method: http.MethodGet, Query: url.Values{"tag": {"a", "b c"}}, Type: "ignored"}, ""},
		"post": {
			Request{Method: http.MethodPost, Type: "recipe-parse", Attributes: map[string]any{"source": "x"}},
			`{"data":{"type":"recipe-parse","attributes":{"source":"x"}}}`,
		},
		"patch": {
			Request{Method: http.MethodPatch, Type: "plans", ID: "p1", Attributes: map[string]any{"name": "n"}},
			`{"data":{"type":"plans","id":"p1","attributes":{"name":"n"}}}`,
		},
		"no body": {Request{Method: http.MethodPost, NoBody: true}, ""},
		"delete":  {Request{Method: http.MethodDelete, Type: "plans"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := tc.req
			r.URL = srv.URL + "/api/v1/x"
			res, err := New(nil).Do(ctx, r)
			if err != nil {
				t.Fatal(err)
			}
			if res.Data != nil || res.Meta != nil {
				t.Fatalf("204 gave %+v", res)
			}
			if seen.Method != r.Method || seen.URL.Path != "/api/v1/x" || seen.URL.RawQuery != r.Query.Encode() {
				t.Errorf("request = %s %s", seen.Method, seen.URL)
			}
			if got := strings.TrimSpace(body); got != tc.body {
				t.Errorf("body = %s, want %s", got, tc.body)
			}
			wantType := ""
			if tc.body != "" {
				wantType = "application/vnd.api+json"
			}
			if got := seen.Header.Get("Content-Type"); got != wantType {
				t.Errorf("Content-Type = %q, want %q", got, wantType)
			}
			if got := seen.Header.Get("Cookie"); got != "access_token=agent-jwt" {
				t.Errorf("Cookie = %q", got)
			}
			if got := seen.Header.Get("X-Request-ID"); got != "req-42" {
				t.Errorf("X-Request-ID = %q", got)
			}
			if got := seen.Header.Get("traceparent"); got != "00-01000000000000000000000000000000-0200000000000000-01" {
				t.Errorf("traceparent = %q", got)
			}
			for _, h := range []string{"Authorization", "X-Tenant-ID", "X-Household-ID"} {
				if got := seen.Header.Get(h); got != "" {
					t.Errorf("%s = %q, want none", h, got)
				}
			}
		})
	}
}

func TestDoErrorText(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		text   string
	}{
		"detail":          {404, `{"errors":[{"title":"Not Found","detail":"Recipe not found"}]}`, "404: Recipe not found"},
		"title":           {409, `{"errors":[{"title":"Conflict"}]}`, "409: Conflict"},
		"no json":         {403, `<html>`, "403: Forbidden"},
		"unauthorized":    {401, `{"errors":[{"detail":"SECRET"}]}`, "Authorization expired. Retry the call."},
		"server error":    {500, `{"errors":[{"detail":"SECRET"}]}`, unavailable},
		"redirect":        {302, ``, unavailable},
		"undecodable 2xx": {200, `SECRET`, unavailable},
		"oversized 2xx":   {200, `{"data":"` + strings.Repeat("a", 8<<20) + `"}`, unavailable},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := New(nil).Do(requestContext(), get(serve(t, tc.status, tc.body)))
			wantError(t, err, tc.status, tc.text)
		})
	}
}

func TestDoDoesNotFollowRedirects(t *testing.T) {
	var followed atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Add(1) }))
	t.Cleanup(target.Close)
	srv := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	t.Cleanup(srv.Close)

	for name, c := range map[string]*Client{"default": New(nil), "supplied": New(&http.Client{})} {
		_, err := c.Do(requestContext(), get(srv.URL))
		wantError(t, err, http.StatusTemporaryRedirect, unavailable)
		if followed.Load() != 0 {
			t.Fatalf("%s client followed the redirect", name)
		}
	}
}

func TestDefaultClient(t *testing.T) {
	c := New(nil)
	if c.hc.Timeout != 10*time.Second {
		t.Errorf("timeout = %s", c.hc.Timeout)
	}
	tr, ok := c.hc.Transport.(*http.Transport)
	if !ok || tr == http.DefaultTransport {
		t.Fatalf("transport = %#v, want its own", c.hc.Transport)
	}
	if tr.Proxy != nil {
		t.Error("proxy environment variables are honored")
	}
}

// The first request succeeds, so that a transport that reuses connections has
// one to reuse, and then retries a GET the peer hangs up on.
func TestDoMakesOneAttempt(t *testing.T) {
	for name, fail := range map[string]func(w http.ResponseWriter, r *http.Request, release <-chan struct{}){
		"500": func(w http.ResponseWriter, _ *http.Request, _ <-chan struct{}) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "SECRET")
		},
		"timeout": func(_ http.ResponseWriter, _ *http.Request, release <-chan struct{}) { <-release },
		"hang up": func(w http.ResponseWriter, _ *http.Request, _ <-chan struct{}) {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
		},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
			t.Run(name+" "+method, func(t *testing.T) {
				var attempts atomic.Int32
				release := make(chan struct{})
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/warm" {
						return
					}
					attempts.Add(1)
					fail(w, r, release)
				}))
				t.Cleanup(srv.Close)
				t.Cleanup(func() { close(release) })

				c := New(nil)
				c.hc.Timeout = 200 * time.Millisecond
				if _, err := c.Do(requestContext(), get(srv.URL+"/warm")); err != nil {
					t.Fatal(err)
				}

				_, err := c.Do(requestContext(), Request{Method: method, URL: srv.URL + "/fail"})

				var de *Error
				if !errors.As(err, &de) || de.Error() != unavailable {
					t.Fatalf("err = %v, want %q", err, unavailable)
				}
				if got := attempts.Load(); got != 1 {
					t.Fatalf("attempts = %d, want 1", got)
				}
			})
		}
	}
}

func TestDoClosedPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	var dials atomic.Int32
	c := New(nil)
	c.hc.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dials.Add(1)
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}

	_, err = c.Do(requestContext(), Request{Method: http.MethodGet, URL: "http://" + addr, Query: url.Values{"search": {"SECRET"}}})

	wantError(t, err, 0, unavailable)
	if got := dials.Load(); got != 1 {
		t.Fatalf("dials = %d, want 1", got)
	}
}
