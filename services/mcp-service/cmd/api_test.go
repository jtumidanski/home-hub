package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools"
)

const (
	listedOrigin = "https://claude.example"
	readKey      = "hh_1111111111111111111111111111111111111111111111111111111111111111"
	writeKey     = "hh_2222222222222222222222222222222222222222222222222222222222222222"
)

type fakeExchanger struct {
	mu         sync.Mutex
	principals map[string]authn.Principal
}

func newFakeExchanger() *fakeExchanger {
	principal := func(level string) authn.Principal {
		return authn.Principal{Token: "jwt", KeyID: uuid.New(), AccessLevel: level}
	}
	return &fakeExchanger{principals: map[string]authn.Principal{
		readKey:  principal("read"),
		writeKey: principal("read_write"),
	}}
}

func (f *fakeExchanger) Exchange(_ context.Context, key string) (authn.Principal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.principals[key]
	if !ok {
		return authn.Principal{}, authn.ErrUnauthorized
	}
	return p, nil
}

func (f *fakeExchanger) revoke(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.principals, key)
}

func (f *fakeExchanger) keyID(key string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.principals[key].KeyID.String()
}

// addProbe adds to s a tool that answers with name and the caller's key ID.
func addProbe(s *mcp.Server, name string) *mcp.Server {
	mcp.AddTool(s, &mcp.Tool{Name: "probe"},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			p, ok := authn.FromContext(ctx)
			text := name + " no principal"
			if ok {
				text = name + " " + p.KeyID.String()
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
		})
	return s
}

func startService(t *testing.T, ex authn.Exchanger) string {
	t.Helper()
	l := logrus.New()
	l.SetOutput(io.Discard)
	router := mux.NewRouter()
	// The service's own servers, so that the listen and cache tests cover them.
	read, full := tools.NewServers(tools.Deps{}, "test")
	mountMCP(router, l, ex, []string{listedOrigin}, addProbe(read, "read"), addProbe(full, "full"))
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv.URL
}

type headerTransport http.Header

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for name, values := range h {
		r.Header[name] = values
	}
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, baseURL, key, origin string) *mcp.ClientSession {
	t.Helper()
	headers := http.Header{"Authorization": {"Bearer " + key}}
	if origin != "" {
		headers.Set("Origin", origin)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             baseURL + "/mcp",
		HTTPClient:           &http.Client{Transport: headerTransport(headers)},
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callProbe(session *mcp.ClientSession) (string, error) {
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "probe"})
	if err != nil {
		return "", err
	}
	return res.Content[0].(*mcp.TextContent).Text, nil
}

func TestStatelessPrincipalReachesHandler(t *testing.T) {
	ex := newFakeExchanger()
	url := startService(t, ex)

	for name, tc := range map[string]struct{ key, origin, server string }{
		"read key":           {readKey, "", "read"},
		"read write key":     {writeKey, "", "full"},
		"with listed origin": {writeKey, listedOrigin, "full"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := callProbe(connect(t, url, tc.key, tc.origin))
			if err != nil {
				t.Fatal(err)
			}
			if want := tc.server + " " + ex.keyID(tc.key); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestToolListIsPrivate(t *testing.T) {
	url := startService(t, newFakeExchanger())

	res, err := connect(t, url, readKey, "").ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.CacheScope != "private" {
		t.Fatalf("cacheScope = %q, want private", res.CacheScope)
	}
}

func TestToolListIsPrivateOnTheWire(t *testing.T) {
	url := startService(t, newFakeExchanger())

	resp := send(t, http.MethodPost, url+"/mcp", readKey, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"cacheScope":"private"`) {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
}

func send(t *testing.T, method, url, key, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestOnlyPostIsServed(t *testing.T) {
	url := startService(t, newFakeExchanger())

	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if got := send(t, method, url+"/mcp", readKey, "").StatusCode; got != http.StatusMethodNotAllowed {
			t.Errorf("%s with a key = %d, want 405", method, got)
		}
		if got := send(t, method, url+"/mcp", "", "").StatusCode; got != http.StatusUnauthorized {
			t.Errorf("%s without a key = %d, want 401", method, got)
		}
	}
	if got := send(t, http.MethodPost, url+"/mcp/other", readKey, "{}").StatusCode; got != http.StatusNotFound {
		t.Errorf("/mcp/other = %d, want 404", got)
	}
}

func TestOversizedRequestIsRefused(t *testing.T) {
	url := startService(t, newFakeExchanger())

	resp := send(t, http.MethodPost, url+"/mcp", readKey, strings.Repeat(" ", 1<<20+1))

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", resp.StatusCode)
	}
}

func TestRevocationTakesEffectWithinASession(t *testing.T) {
	ex := newFakeExchanger()
	session := connect(t, startService(t, ex), writeKey, "")
	if _, err := callProbe(session); err != nil {
		t.Fatal(err)
	}

	ex.revoke(writeKey)

	if got, err := callProbe(session); err == nil {
		t.Fatalf("revoked key still served: %q", got)
	}
}

// A listen that the server honors never ends: it would hold a connection open
// past the write timeout and past revocation of its key.
func TestListenStreamCompletes(t *testing.T) {
	url := startService(t, newFakeExchanger())
	body := `{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{` +
		`"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28",` +
		`"io.modelcontextprotocol/clientInfo":{"name":"test","version":"1.0.0"},` +
		`"io.modelcontextprotocol/clientCapabilities":{}},` +
		`"notifications":{"toolsListChanged":true,"promptsListChanged":true,` +
		`"resourcesListChanged":true,"resourceSubscriptions":["file:///x"]}}}`

	for name, key := range map[string]string{"read key": readKey, "read write key": writeKey} {
		t.Run(name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, url+"/mcp", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+key)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("Mcp-Protocol-Version", "2026-07-28")
			req.Header.Set("Mcp-Method", "subscriptions/listen")
			resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()

			got, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("stream did not complete: %v; read %s", err, got)
			}
			// The result, which follows the acknowledgement, proves the request
			// was served rather than refused.
			if resp.StatusCode != http.StatusOK || !strings.Contains(string(got), `"result":`) {
				t.Fatalf("status = %d, body = %s", resp.StatusCode, got)
			}
		})
	}
}
