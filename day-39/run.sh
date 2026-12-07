#!/bin/bash
# Kun 39: Zamonaviy Go — iteratorlar
set -e
cd "$(dirname "$0")"

echo "🚀 Demo:"
go run .

echo ""
echo "🧪 Testlar:"
go test -v -race -count=1 ./...

echo ""
echo "⚡ Benchmark: oraliq slice'lar vs iterator zanjiri"
go test -run='^$' -bench=. -benchmem .
