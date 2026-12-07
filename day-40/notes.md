# Kun 40: Yakuniy loyiha — URL Shortener servis

## Kirish

40 kun davomida Go'ning asoslaridan production ko'nikmalarigacha o'rgandik. Bugun hammasini **bitta haqiqiy loyiha**da birlashtiramiz:
**URL Shortener** — uzun havolani qisqasiga aylantiradigan servis (bit.ly kabi).

```
POST /api/links {"url":"https://go.dev/doc/effective_go"}
  → {"short_url":"http://localhost:8080/aZ3kP9q", ...}

GET /aZ3kP9q
  → 302 Found, Location: https://go.dev/doc/effective_go
```

## Loyiha tuzilmasi

```
day-40/
├── code.go                         → main + run(): composition root, server, graceful shutdown
├── Dockerfile, .dockerignore       → multi-stage build, distroless image (~15 MB)
├── go.mod                          → module day-40 (tashqi bog'liqlik YO'Q — faqat standart kutubxona)
└── internal/
    ├── config/config.go            → flag + env + standart qiymatlar, errors.Join
    ├── shortener/                  → DOMAIN + SERVICE (yurak)
    │   ├── link.go                 → Link, Expired(), xatolar
    │   ├── code.go                 → RandomCode: crypto/rand, modulo bias'siz base62
    │   └── service.go              → Shorten/Resolve/Stats, URL validatsiya, functional options
    ├── store/memory.go             → xotiradagi ombor (RWMutex)
    ├── ratelimit/limiter.go        → token bucket (IP bo'yicha)
    └── httpapi/
        ├── handlers.go             → endpoint'lar, DTO, xato xaritasi, embed index.html
        ├── middleware.go           → RequestID, Logger, Recoverer, RateLimit, Chain
        └── static/index.html       → oddiy veb-forma
```

## Qaysi kunda nima o'rganilgan edi

| Kun | Mavzu | Loyihada qayerda |
|-----|-------|------------------|
| 2, 12 | Funksiyalar, variadic, generics | `NewService(store, opts ...Option)` |
| 8, 9 | Mutex, atomic, context | `store.Memory`, `ratelimit.Limiter`, har metodda `ctx` |
| 9, 34 | Xatolar: sentinel, tur, `%w`, `errors.Is/As` | `ErrNotFound`, `*ValidationError`, `writeServiceError` |
| 10, 33 | Interfeyslar, DI | `shortener.Store`, `httpapi.Service`, `httpapi.Allower` |
| 18, 33 | Testing: table, stub, httptest | har paketda `*_test.go` |
| 20–22 | HTTP server, middleware | `httpapi` |
| 24, 26 | flag, env (12-factor) | `config.Load` |
| 25 | slog | JSON loglar, request ID bilan |
| 27 | Graceful shutdown | `run()` dagi `signal.NotifyContext` + `srv.Shutdown` |
| 31 | Rate limiting | `ratelimit` (token bucket) |
| 34 | Clean Architecture | `internal/` qatlamlari |
| 35 | `crypto/rand`, xavfsizlik | `RandomCode`, `normalizeURL`, `clientIP` |
| 38 | embed | `//go:embed static/index.html` |
| 39 | `min`, `range int` | `ratelimit`, `Shorten` dagi `for range maxAttempts` |

---

## Ishga tushirish

```bash
cd day-40
go test -race -cover ./...       # testlar (coverage 90%+)
go run .                         # http://localhost:8080
go run . -addr :9090 -rate 2 -burst 5
BASE_URL=https://sho.rt RATE_LIMIT=10 go run .

# Docker
docker build -t shortener .
docker run --rm -p 8080:8080 shortener
```

### API

```bash
# Qisqartirish (avtomatik kod)
curl -X POST localhost:8080/api/links -d '{"url":"https://go.dev/doc/"}'

# O'z kodingiz va 1 soatlik muddat bilan
curl -X POST localhost:8080/api/links -d '{"url":"https://go.dev","code":"godev","ttl_seconds":3600}'

# Redirect
curl -i localhost:8080/godev

# Statistika
curl localhost:8080/api/links/godev
```

| Holat | Status |
|-------|--------|
| Yaratildi | **201 Created** + `Location` |
| Redirect | **302 Found** |
| JSON buzuq / noma'lum maydon | 400 |
| URL/kod/TTL yaroqsiz | 422 |
| Kod band | **409 Conflict** |
| Topilmadi | 404 |
| Muddati tugagan | **410 Gone** |
| Juda ko'p so'rov | **429** + `Retry-After` |
| Ichki xato / panic | 500 |

---

## 1. Domain va Service (`internal/shortener`)

### Functional Options pattern

```go
type Option func(*Service)

func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

svc := shortener.NewService(store)                                   // standart qiymatlar
svc := shortener.NewService(store, shortener.WithMaxTTL(24*time.Hour)) // faqat keragini o'zgartiramiz
```
- Konstruktor **o'qishga oson**: `NewService(store, nil, nil, 0)` kabi "sirli" argumentlar yo'q.
- Yangi opsiya qo'shish **eski kodni buzmaydi**.
- Go'da juda keng tarqalgan (gRPC, zap, ...).

### Tasodifiy kodlar va modulo bias

```go
if b >= 248 { continue }      // 248 = 62 × 4
out = append(out, alphabet[b%62])
```
Bayt 0–255. Agar shunchaki `b % 62` qilsak: 256 = 62×4 + **8** → dastlabki 8 belgi boshqalardan **ko'proq** chiqadi.
Yechim — **rejection sampling**: 248 va undan kattasini tashlaymiz.

**Nega `crypto/rand`?** `math/rand` bilan hujumchi keyingi kodlarni **taxmin qilib**, boshqalarning (ehtimol maxfiy) havolalarini topishi mumkin.

### To'qnashuv (collision)

7 belgi = 62⁷ ≈ 3.5 trillion variant — lekin to'qnashuv ehtimoli **nol emas**. Shuning uchun:
```go
for range maxAttempts {
    code, _ := s.newCode()
    err = s.store.Save(ctx, link)          // ombor "band" desa...
    if errors.Is(err, ErrCodeTaken) { continue } // ...yangi kod bilan qayta urinamiz
}
```
Ombor `Save` da "bor bo'lsa — rad et" qiladi (**eskisini bosib ketmaydi**). SQL'da bu `UNIQUE` cheklovi.

### Xavfsiz URL validatsiyasi

```go
if scheme != "http" && scheme != "https" { ... }
```
**Open redirect** va XSS: `javascript:alert(document.cookie)` ga redirect qilish — hujumchi sizning domeningiz orqali zararli kod ishlatadi.
Faqat `http`/`https` ruxsat etiladi.

### `Expired(now)` — sof metod

```go
func (l Link) Expired(now time.Time) bool
```
`time.Now()` ni ichkarida chaqirmaymiz — vaqtni parametr qilib olamiz. Natija: test oson, metod **bashorat qilinadigan**.

---

## 2. Store (`internal/store`)

```go
l.Clicks++
m.links[code] = l // map qiymati — struct NUSXASI
```
⚠️ `m.links[code].Clicks++` — **kompilyatsiya xatosi**: map elementining manzilini olib bo'lmaydi (map o'sganda elementlar ko'chadi).
Yechim: nusxa → o'zgartirish → qayta yozish (yoki `map[string]*Link`).

"O'qi-o'zgartir-yoz" **bitta qulf ichida** — aks holda parallel so'rovlar bosishlarni "yo'qotadi" (`TestMemory_ConcurrentClicks`).

---

## 3. Rate limiter — Token Bucket

```
chelak sig'imi (burst) = 3,  to'ldirish (rate) = 2 token/soniya

t=0.0s  [●●●]  so'rov → [●●○] ✅  → [●○○] ✅ → [○○○] ✅ → ❌ 429
t=0.5s  [●○○]  (0.5s × 2 = 1 token qo'shildi) → ✅
```
"Dangasa" to'ldirish: taymer yo'q — so'rov kelganda `o'tgan_vaqt × rate` token qo'shiladi.
Faqat `POST /api/links` cheklangan — yaratish "qimmat" va spam uchun qulay.

---

## 4. Middleware zanjiri

```go
Chain(mux, RequestID, Logger(log), Recoverer(log))
// so'rov:  RequestID → Logger → Recoverer → mux → handler
```

| Middleware | Vazifasi |
|------------|----------|
| `RequestID` | Har so'rovga noyob ID (`X-Request-ID`), context orqali loglarga |
| `Logger` | metod, yo'l, status, davomiylik — `slog` JSON |
| `Recoverer` | panic → 500 + stack trace logda; server yiqilmaydi |
| `RateLimit` | 429 + `Retry-After` |

**Tartib muhim:** `RequestID` birinchi — qolganlar ID ni ishlata olishi uchun. `Recoverer` — `Logger` ichida, shunda panic'li so'rov ham 500 status bilan loglanadi.

### `X-Forwarded-For` ga ishonmang
Mijoz bu header'ni **o'zi yozishi** mumkin → har so'rovda boshqa "IP" → rate limit aylanib o'tiladi.
Faqat ishonchli proksi (nginx, load balancer) ortida va faqat **proksi qo'shgan** qiymatni ishlating.

---

## 5. Config — ustuvorlik

```
flag  >  env  >  standart
```
```go
func Load(args []string, getenv func(string) string) (Config, error)
```
- `os.Args`, `os.Getenv` ni **to'g'ridan-to'g'ri ishlatmaymiz** → testda istalgan qiymat, global holat o'zgarmaydi.
- `flag.NewFlagSet(..., flag.ContinueOnError)` — global `flag.CommandLine` emas; xatoda `os.Exit` emas, `error`.
- `errors.Join(errs...)` — **barcha** xatolarni birdaniga ko'rsatadi (foydalanuvchi bittasini tuzatib, keyingisiga qoqilmaydi).

---

## 6. 301 vs 302

| | 301 Moved Permanently | 302 Found |
|--|----------------------|-----------|
| Brauzer keshlaydimi | ✅ Ha | ❌ Yo'q |
| Bosishlarni sanash | ❌ Keyingi safar serverga kelmaydi | ✅ |
| Manzilni o'zgartirish | ❌ Keshlangan | ✅ |

Analitika kerak — **302**.

---

## 7. Docker — multi-stage build

```dockerfile
FROM golang:1.26-alpine AS build
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /shortener .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /shortener /shortener
ENTRYPOINT ["/shortener"]
```

- **1-bosqich** — kompilyator bilan (~300 MB), **2-bosqich** — faqat binar (**~15 MB**).
- `CGO_ENABLED=0` — to'liq statik binar (C kutubxonalarisiz).
- `distroless:nonroot` — shell yo'q, root emas → hujum yuzasi minimal.
- `embed` tufayli `index.html` ni alohida ko'chirish shart emas.
- Go'ning kuchli tomoni: **bitta statik binar** — deploy juda oddiy.

---

## 8. Testlar

```bash
go test -race -cover ./...
```
```
internal/config      93%
internal/httpapi     95%
internal/ratelimit  100%
internal/shortener   91%
internal/store       92%
```

Muhim usullar:
- **`package shortener_test`** — "qora quti" testi: faqat eksport qilingan API orqali (foydalanuvchi ko'zi bilan).
- **Muzlatilgan soat** pointer orqali: `now = now.Add(time.Hour)` → muddat tugashini **kutmasdan** tekshiramiz.
- **`seqCodes("AAAAAAA", "AAAAAAA", "BBBBBBB")`** — to'qnashuvni **aniq** qayta yaratish.
- **Stub'lar:** `allowAll`/`denyAll` (limiter), `panicService` (recoverer).
- **`-race`:** 1000 parallel bosish — bittasi ham yo'qolmasligi kerak.

---

## Production uchun keyingi qadamlar

Bu loyiha o'rganish uchun to'liq ishlaydi, lekin haqiqiy servisga:

1. **Doimiy ombor** — PostgreSQL (`UNIQUE(code)`) yoki Redis. `store.Postgres` yozing — service o'zgarmaydi.
2. **Kesh** — mashhur havolalar uchun (Kun 30).
3. **Rate limiter tozalash** — eski chelaklarni o'chirish (aks holda xotira o'sadi).
4. **Metrikalar** — Prometheus: so'rovlar soni, kechikish, 429/5xx.
5. **Autentifikatsiya** — havolalar egasi, o'chirish huquqi (Kun 35).
6. **Bosishlarni asinxron yozish** — har redirect'da bazaga yozmaslik, navbat orqali (Kun 37).
7. **CI** — GitHub Actions: `go vet`, `go test -race`, `golangci-lint`, Docker build.

## Mashqlar

1. `DELETE /api/links/{code}` qo'shing (qaysi qatlamlarni o'zgartirish kerak?).
2. `GET /api/links?limit=10` — eng ko'p bosilgan havolalar (Kun 39 dagi `slices.SortFunc` + `cmp`).
3. Kun 23 dagi SQLite bilan `store.SQLite` yozing.
4. Rate limiter'ga eski chelaklarni tozalaydigan fon goroutine qo'shing (`time.Ticker` + `context`).
5. `run()` uchun integratsion test: `-addr 127.0.0.1:0`, so'rov yuborish, keyin `syscall.Kill(os.Getpid(), syscall.SIGTERM)`.

---

## 🎓 40 kunlik yo'l — xulosa

Siz endi bilasiz:
- **Til asoslari:** turlar, funksiyalar, struct, interfeys, pointer, generics, xatolar.
- **Concurrency:** goroutine, kanal, `select`, `sync`, `context`, worker pool, pipeline.
- **Standart kutubxona:** `net/http`, `encoding/json`, `database/sql`, `log/slog`, `html/template`, `embed`, `crypto`.
- **Sifat:** table-driven testlar, mock/stub/fake, fuzz, benchmark, pprof, `-race`.
- **Arxitektura:** qatlamlar, DI, middleware, graceful shutdown, rate limit, retry, circuit breaker, pub/sub.

### Keyin nima o'qish kerak
- 📘 [Effective Go](https://go.dev/doc/effective_go) va [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- 📗 "The Go Programming Language" (Donovan & Kernighan), "Learning Go" (Jon Bodner), "100 Go Mistakes" (Teiva Harsanyi)
- 🛠 [Go standart kutubxona manbalari](https://cs.opensource.google/go/go) — eng yaxshi Go kodi namunasi
- 🚀 O'z loyihangizni yozing va open source'ga hissa qo'shing!

**Omad, Gopher! 🐹**
