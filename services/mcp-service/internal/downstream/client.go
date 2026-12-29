// Package downstream calls Home Hub's REST endpoints as the agent.
package downstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/shared/go/logging"
)

const (
	timeout          = 10 * time.Second
	maxResponseBytes = 8 << 20
	mediaType        = "application/vnd.api+json"
)

// Client makes each call exactly once: a repeated write could duplicate data.
type Client struct{ hc *http.Client }

// New returns a client that sends with hc and never follows redirects. A nil
// hc gives a 10 second timeout and a transport of its own.
func New(hc *http.Client) *Client {
	if hc == nil {
		// net/http resends some requests that fail on a reused connection, so
		// connections are not reused. HTTP/2 has retries of its own. No proxy
		// is set, because the cookie would pass through it.
		protocols := new(http.Protocols)
		protocols.SetHTTP1(true)
		hc = &http.Client{
			Timeout:   timeout,
			Transport: &http.Transport{DisableKeepAlives: true, Protocols: protocols},
		}
	}
	owned := *hc
	owned.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{hc: &owned}
}

// Request is one call. An empty Type, ID or Attributes is left out of the
// body; a GET, a DELETE or NoBody sends none.
type Request struct {
	Method, URL string
	Query       url.Values
	Type, ID    string
	Attributes  map[string]any
	NoBody      bool
}

// Result is a flattened response. Data is nil, one object or a list; numbers
// in it and in Meta are json.Number.
type Result struct {
	Data any
	Meta map[string]any
}

type resource struct {
	Type       string         `json:"type,omitempty"`
	ID         string         `json:"id,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

// Do sends r with the principal's token. Every error is an *Error.
func (c *Client) Do(ctx context.Context, r Request) (Result, error) {
	requestID, _ := logging.FieldsFromContext(ctx)["request_id"].(string)
	fail := func(status int, message string) (Result, error) {
		return Result{}, &Error{Status: status, Message: message, RequestID: requestID}
	}

	req, err := newRequest(ctx, r)
	if err != nil {
		return fail(0, "")
	}
	if principal, ok := authn.FromContext(ctx); ok {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: principal.Token})
	}
	if requestID != "" {
		req.Header.Set("X-Request-ID", requestID)
	}
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.hc.Do(req)
	if err != nil {
		return fail(0, "")
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))

	switch status := resp.StatusCode; {
	case status >= 400:
		return fail(status, errorMessage(status, body))
	case status >= 300:
		return fail(status, "")
	case err != nil:
		return fail(0, "")
	case len(body) > maxResponseBytes:
		return fail(status, "")
	case len(bytes.TrimSpace(body)) == 0:
		return Result{}, nil
	}
	result, err := decode(body)
	if err != nil {
		return fail(resp.StatusCode, "")
	}
	return result, nil
}

func newRequest(ctx context.Context, r Request) (*http.Request, error) {
	target := r.URL
	if len(r.Query) > 0 {
		target += "?" + r.Query.Encode()
	}
	var body io.Reader
	if !r.NoBody && r.Method != http.MethodGet && r.Method != http.MethodDelete {
		encoded, err := json.Marshal(map[string]resource{"data": {Type: r.Type, ID: r.ID, Attributes: r.Attributes}})
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, target, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", mediaType)
	}
	req.Header.Set("Accept", mediaType)
	return req, nil
}

// decode reads a JSON:API document. links, relationships and included are
// dropped.
func decode(body []byte) (Result, error) {
	var doc struct {
		Data any            `json:"data"`
		Meta map[string]any `json:"meta"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return Result{}, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Result{}, errors.New("data after the document")
	}
	data := doc.Data
	if list, ok := data.([]any); ok {
		for i := range list {
			list[i] = flatten(list[i])
		}
	} else {
		data = flatten(data)
	}
	return Result{Data: stripImages(data), Meta: doc.Meta}, nil
}

// flatten turns a resource object into its attributes plus id. Anything else,
// such as an element of a plain array, is returned unchanged.
func flatten(v any) any {
	object, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if _, ok := object["type"].(string); !ok {
		return v
	}
	attributes, hasAttributes := object["attributes"].(map[string]any)
	id, hasID := object["id"]
	if !hasAttributes && !hasID {
		return v
	}
	out := make(map[string]any, len(attributes)+1)
	for name, value := range attributes {
		out[name] = value
	}
	if hasID {
		out["id"] = id
	}
	return out
}

// stripImages removes every "image" key, at any depth.
func stripImages(v any) any {
	switch v := v.(type) {
	case map[string]any:
		delete(v, "image")
		for _, child := range v {
			stripImages(child)
		}
	case []any:
		for _, child := range v {
			stripImages(child)
		}
	}
	return v
}
