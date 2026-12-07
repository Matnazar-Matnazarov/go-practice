#!/bin/bash
# Kun 38: Templates va embed
set -e
cd "$(dirname "$0")"

echo "🚀 Demo:"
go run .

echo ""
echo "🧪 Testlar:"
go test -v -race -count=1 ./...

echo ""
echo "🌐 Veb-saytni ko'rish uchun: go run . -serve  →  http://localhost:8080"
