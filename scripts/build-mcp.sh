#!/bin/bash
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "Building mcp-service..."
cd "$ROOT_DIR/services/mcp-service"
go build ./...
echo "mcp-service built."
