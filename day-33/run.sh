#!/bin/bash
# Kun 33: Kengaytirilgan Testing — barcha test turlarini ketma-ket ishga tushiradi.
set -e # biror buyruq xato bilan tugasa — skript darhol to'xtaydi

cd "$(dirname "$0")" # skript qayerdan chaqirilmasin, day-33 papkasiga o'tamiz

echo "🚀 1. Demo dastur:"
go run .

echo ""
echo "🧪 2. Barcha testlar (-v batafsil, -race data race qidiradi):"
go test -v -race -count=1 ./...

echo ""
echo "⏩ 3. Faqat tez testlar (-short sekin testlarni o'tkazib yuboradi):"
go test -short -count=1 ./...

echo ""
echo "📊 4. Coverage (qamrov):"
go test -cover ./...

echo ""
echo "🎲 5. Fuzz test (10 soniya tasodifiy kirishlar):"
go test -run='^$' -fuzz=FuzzSlugify -fuzztime=10s .
