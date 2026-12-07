#!/bin/bash
# Kun 34: Clean Architecture REST API
set -e                # xato bo'lsa to'xtash
cd "$(dirname "$0")"  # day-34 papkasiga o'tish

echo "🧪 Testlar (barcha qatlamlar):"
go test -race -count=1 ./...

echo ""
echo "🚀 Server ishga tushmoqda: http://localhost:8080  (to'xtatish: Ctrl+C)"
echo "   Boshqa terminalda sinab ko'ring:"
echo "   curl localhost:8080/books"
echo "   curl -X POST localhost:8080/books -d '{\"title\":\"Sarob\",\"author\":\"Abdulla Qahhor\",\"year\":1937}'"
go run .
