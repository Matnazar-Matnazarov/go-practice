#!/bin/bash
# Kun 35: Authentication (PBKDF2, JWT, middleware)
set -e
cd "$(dirname "$0")"

echo "🚀 Demo:"
go run .

echo ""
echo "🧪 Testlar:"
go test -v -race -count=1 ./...

echo ""
echo "⏱️  Parol hash'lash benchmark (nega ataylab sekin?):"
go test -run='^$' -bench=Hash -benchtime=3x .
