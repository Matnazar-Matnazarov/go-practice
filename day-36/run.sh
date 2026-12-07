#!/bin/bash
# Kun 36: Resilience Patterns
set -e
cd "$(dirname "$0")"

echo "🚀 Demo:"
go run .

echo ""
echo "🧪 Testlar (synctest — soxta vaqt, shuning uchun bir zumda tugaydi):"
go test -v -race -count=1 ./...
