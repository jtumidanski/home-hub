// Package toolstest drives the tools through a real MCP client against fake
// downstream services. Only tests may import it.
package toolstest

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/ratelimit"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/tools"
	"github.com/jtumidanski/home-hub/shared/go/logging"
)

// RequestID is the request ID of every call to the harness.
const RequestID = "req-toolstest"

// RecordedRequest is a request a fake downstream received.
type RecordedRequest struct {
	Service, Method, Path string
	Query                 url.Values
	Header                http.Header
	Body                  string
}

type response struct {
	status int
	body   string
}

// Harness is one key connected to the tools.
type Harness struct {
	// Principal is who the next call acts for.
	Principal authn.Principal

	t       testing.TB
	session *mcp.ClientSession
	hook    *logtest.Hook

	mu       sync.Mutex
	routes   map[string]response // by service, method and path
	funcs    map[string]func(RecordedRequest) (int, string)
	requests []RecordedRequest
	now      time.Time // zero means the real clock
}

// New connects a client whose key has accessLevel, "read" or "read_write".
func New(t testing.TB, accessLevel string) *Harness {
	t.Helper()
	log, hook := logtest.NewNullLogger()
	h := &Harness{
		t:      t,
		hook:   hook,
		routes: map[string]response{},
		funcs:  map[string]func(RecordedRequest) (int, string){},
		Principal: authn.Principal{
			Token: "toolstest-jwt", KeyID: uuid.New(), UserID: uuid.New(),
			TenantID: uuid.New(), HouseholdID: uuid.New(), AccessLevel: accessLevel,
		},
	}
	read, full := tools.NewServers(tools.Deps{
		API: downstream.New(nil),
		URLs: tools.URLs{
			Account:  h.fake("account"),
			Recipe:   h.fake("recipe"),
			Category: h.fake("category"),
			Shopping: h.fake("shopping"),
		},
		Limiter: ratelimit.NewSlidingWindow(120, time.Minute),
		Log:     log,
		Now:     h.clock,
	}, "test")

	handler := mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server {
			if principal, ok := authn.FromContext(r.Context()); ok && principal.CanWrite() {
				return full
			}
			return read
		},
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := logging.WithField(r.Context(), "request_id", RequestID)
		handler.ServeHTTP(w, r.WithContext(authn.WithPrincipal(ctx, h.Principal)))
	}))
	t.Cleanup(srv.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "toolstest", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: srv.URL, MaxRetries: -1, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	h.session = session
	return h
}

// fake starts the downstream service of that name and returns its URL.
func (h *Harness) fake(service string) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			h.t.Errorf("%s: read body: %v", service, err)
		}
		h.mu.Lock()
		recorded := RecordedRequest{
			Service: service, Method: r.Method, Path: r.URL.Path,
			Query: r.URL.Query(), Header: r.Header.Clone(), Body: string(body),
		}
		h.requests = append(h.requests, recorded)
		res, ok := h.routes[service+" "+r.Method+" "+r.URL.Path]
		respond := h.funcs[service+" "+r.Method+" "+r.URL.Path]
		h.mu.Unlock()
		if respond != nil {
			// Called unlocked, so that it can use the harness.
			res.status, res.body = respond(recorded)
		} else if !ok {
			h.t.Errorf("unexpected request to %s: %s %s", service, r.Method, r.URL.Path)
			res = response{status: http.StatusInternalServerError}
		}
		w.Header().Set("Content-Type", "application/vnd.api+json")
		w.WriteHeader(res.status)
		_, _ = io.WriteString(w, res.body)
	}))
	h.t.Cleanup(srv.Close)
	return srv.URL
}

// Handle answers service ("account", "recipe", "category" or "shopping") on
// methodAndPath, such as "GET /api/v1/recipes".
func (h *Harness) Handle(service, methodAndPath string, status int, body string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.routes[service+" "+methodAndPath] = response{status: status, body: body}
}

// HandleFunc is Handle with a reply chosen for each request.
func (h *Harness) HandleFunc(service, methodAndPath string, respond func(RecordedRequest) (status int, body string)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.funcs[service+" "+methodAndPath] = respond
}

// SetNow fixes the clock of the tools.
func (h *Harness) SetNow(now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = now
}

func (h *Harness) clock() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.now.IsZero() {
		return time.Now()
	}
	return h.now
}

// Call calls a tool and returns its text. A protocol error fails the test.
func (h *Harness) Call(name string, args map[string]any) (text string, isError bool) {
	h.t.Helper()
	res, err := h.session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		h.t.Fatalf("call %s: %v", name, err)
	}
	if len(res.Content) != 1 || res.StructuredContent != nil {
		h.t.Fatalf("call %s: %d content blocks, structured content %v", name, len(res.Content), res.StructuredContent)
	}
	content, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		h.t.Fatalf("call %s: content is %T", name, res.Content[0])
	}
	return content.Text, res.IsError
}

// CallRaw calls a tool and returns what the client got, for a call that may be
// refused by the protocol.
func (h *Harness) CallRaw(name string, args map[string]any) (*mcp.CallToolResult, error) {
	return h.session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
}

// Tools lists the tools the key sees.
func (h *Harness) Tools() []*mcp.Tool {
	h.t.Helper()
	res, err := h.session.ListTools(context.Background(), nil)
	if err != nil {
		h.t.Fatalf("list tools: %v", err)
	}
	if res.NextCursor != "" {
		h.t.Fatalf("list tools: more than one page")
	}
	return res.Tools
}

// InitializeResult is what the server told the client on connecting.
func (h *Harness) InitializeResult() *mcp.InitializeResult {
	return h.session.InitializeResult()
}

// Requests returns what the downstream services received, in order.
func (h *Harness) Requests() []RecordedRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.requests)
}

// Logs returns what the tools logged.
func (h *Harness) Logs() []*logrus.Entry { return h.hook.AllEntries() }
