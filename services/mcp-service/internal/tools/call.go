package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
	"github.com/jtumidanski/home-hub/shared/go/logging"
)

var (
	errPanic      = errors.New("tool handler panicked")
	errBadPayload = errors.New("unexpected response shape")
)

// wrap puts the steps every tool call takes around h: access check, rate
// limit, handler, error mapping and, for a write, the log.
func wrap[In any](d Def, deps Deps, h func(context.Context, Deps, In) (any, error), targets func(In, any) Targets) mcp.ToolHandlerFor[In, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		start := deps.now()
		requestID, _ := logging.FieldsFromContext(ctx)["request_id"].(string)
		principal, ok := authn.FromContext(ctx)
		refuse := func(reason, text string) (*mcp.CallToolResult, any, error) {
			keyID := ""
			if ok {
				keyID = principal.KeyID.String()
			}
			deps.Log.WithFields(logrus.Fields{
				"reason": reason, "key_id": keyID, "tool": d.Name, "request_id": requestID,
			}).Warn("tool call refused")
			return nil, nil, errors.New(text)
		}

		if !ok || (d.Write && !principal.CanWrite()) {
			return refuse("access_denied", "This API key has read-only access and cannot use "+d.Name+".")
		}
		if allowed, retryAfter := deps.Limiter.Allow(principal.KeyID, start); !allowed {
			seconds := max(1, int(math.Ceil(retryAfter.Seconds())))
			return refuse("rate_limited", fmt.Sprintf("Rate limit exceeded. Retry in %d seconds.", seconds))
		}

		out, err := recovered(ctx, d.Name, requestID, deps, h, in)
		var result *mcp.CallToolResult
		if err == nil {
			result, err = textResult(out)
		}
		if err != nil {
			out = nil
		}

		if d.Write {
			outcome := "ok"
			if err != nil {
				outcome = "error"
			}
			ids := Targets{}
			if targets != nil {
				ids = targets(in, out)
			}
			deps.Log.WithFields(logrus.Fields{
				"request_id":   requestID,
				"key_id":       principal.KeyID.String(),
				"user_id":      principal.UserID.String(),
				"tenant_id":    principal.TenantID.String(),
				"household_id": principal.HouseholdID.String(),
				"tool":         d.Name,
				"targets":      ids,
				"outcome":      outcome,
				"duration_ms":  deps.now().Sub(start).Milliseconds(),
			}).Info("mcp_write")
		}

		if err != nil {
			return nil, nil, agentError(err, requestID)
		}
		return result, nil, nil
	}
}

// recovered runs h and turns a panic into an error. The panic value is not
// logged, because it can hold stored content.
func recovered[In any](ctx context.Context, tool, requestID string, deps Deps, h func(context.Context, Deps, In) (any, error), in In) (out any, err error) {
	defer func() {
		if r := recover(); r != nil {
			deps.Log.WithFields(logrus.Fields{
				"tool": tool, "request_id": requestID, "panic_type": fmt.Sprintf("%T", r),
			}).Error("tool handler panicked")
			out, err = nil, errPanic
		}
	}()
	return h(ctx, deps, in)
}

// textResult returns out as one JSON text block.
func textResult(out any) (*mcp.CallToolResult, error) {
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(encoded)}}}, nil
}

// agentError passes on a refused argument or a downstream failure and hides
// the cause of anything else.
func agentError(err error, requestID string) error {
	var input inputError
	var failed *downstream.Error
	if errors.As(err, &input) || errors.As(err, &failed) {
		return err
	}
	return errors.New(downstream.Unavailable(requestID))
}

type listResult struct {
	Items []any          `json:"items"`
	Meta  map[string]any `json:"meta,omitempty"`
}

// one is the output of a call that answers with a single resource.
func one(res downstream.Result, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	object, ok := res.Data.(map[string]any)
	if !ok {
		return nil, errBadPayload
	}
	return object, nil
}

// list is the output of a call that answers with a list.
func list(res downstream.Result, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	items, ok := res.Data.([]any)
	if !ok && res.Data != nil {
		return nil, errBadPayload
	}
	if items == nil {
		items = []any{}
	}
	return listResult{Items: items, Meta: res.Meta}, nil
}

// getOne and getList read one resource or a list from target.
func getOne(ctx context.Context, d Deps, target string) (any, error) {
	return one(d.API.Do(ctx, downstream.Request{Method: http.MethodGet, URL: target}))
}

func getList(ctx context.Context, d Deps, target string) (any, error) {
	return list(d.API.Do(ctx, downstream.Request{Method: http.MethodGet, URL: target}))
}
