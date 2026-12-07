#!/bin/bash
# Kun 37: Event-Driven (Pub/Sub + Job Queue)
set -e
cd "$(dirname "$0")"

echo "🚀 Demo (onlayn do'kon ssenariysi):"
go run .

echo ""
echo "🧪 Testlar (-race bilan):"
go test -v -race -count=1 ./...
