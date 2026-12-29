package main

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
)

const (
	mcpPath             = "/mcp"
	maxRequestBodyBytes = 1 << 20
)

// mountMCP serves MCP at /mcp. Every method is authenticated first; a key with
// write access gets the full server and any other key the read server.
func mountMCP(router *mux.Router, l *logrus.Logger, ex authn.Exchanger, allowedOrigins []string, read, full *mcp.Server) {
	handler := mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server {
			principal, ok := authn.FromContext(r.Context())
			if !ok {
				return nil
			}
			if principal.CanWrite() {
				return full
			}
			return read
		},
		&mcp.StreamableHTTPOptions{
			Stateless:           true,
			JSONResponse:        true,
			MaxRequestBodyBytes: maxRequestBodyBytes,
		},
	)
	router.Handle(mcpPath, authn.Middleware(l, ex, allowedOrigins)(handler))
}
