#!/bin/bash
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "Building sports-service..."
cd "$ROOT_DIR/services/sports-service"
go build ./...
echo "sports-service built."
