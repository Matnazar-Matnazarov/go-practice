#!/bin/bash
# Kun 40: Yakuniy loyiha — URL Shortener
set -e
cd "$(dirname "$0")"

echo "🧪 Testlar (barcha paketlar, -race, coverage):"
go test -race -count=1 -cover ./...

echo ""
echo "🚀 Server: http://localhost:8080  (to'xtatish: Ctrl+C)"
echo "   Boshqa terminalda:"
echo "   curl -X POST localhost:8080/api/links -d '{\"url\":\"https://go.dev\",\"code\":\"godev\"}'"
echo "   curl -i localhost:8080/godev"
echo "   curl localhost:8080/api/links/godev"
go run .
