#!/bin/bash
set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "Building all services..."

"$SCRIPT_DIR/build-auth.sh"
"$SCRIPT_DIR/build-account.sh"
"$SCRIPT_DIR/build-productivity.sh"
"$SCRIPT_DIR/build-weather.sh"
"$SCRIPT_DIR/build-sports.sh"
"$SCRIPT_DIR/build-recipe.sh"
"$SCRIPT_DIR/build-mcp.sh"
"$SCRIPT_DIR/build-frontend.sh"

for service in calendar-service package-service category-service shopping-service dashboard-service tracker-service workout-service; do
  echo "Building $service..."
  cd "$ROOT_DIR/services/$service"
  go build ./...
  echo "$service built."
done

echo "All builds complete."
