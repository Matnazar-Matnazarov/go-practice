# Kun 36: Resilience Patterns — Retry, Backoff, Jitter, Timeout, Circuit Breaker

## Kirish

Real tizimda **hamma narsa** buziladi: tarmoq uziladi, baza qayta ishga tushadi, tashqi API 503 qaytaradi.
Savol "buziladimi?" emas, **"buzilganda nima bo'ladi?"**.

**Resilience** (chidamlilik) — bitta qism ishdan chiqqanda butun tizim yiqilmasligi.
Bugungi pattern'lar:

| Pattern | Savol | Fayl |
|---------|-------|------|
| **Retry** | Vaqtinchalik xatoda qayta urinish | `retry.go` |
| **Exponential backoff** | Har urinish orasida qancha kutish? | `retry.go` |
| **Jitter** | Minglab mijoz bir vaqtda urinmasligi uchun | `retry.go` |
| **Timeout** | Abadiy kutib qolmaslik | `context.WithTimeout` |
| **Circuit breaker** | O'lgan servisga so'rov yuborishni to'xtatish | `breaker.go` |
| **Xato tasnifi** | Qaysi xatoga qayta urinish kerak? | `fetch.go` |

```bash
cd day-36
go run .
go test -v -race ./...
```

---

## 1. Retry — qayta urinish

```go
err := Retry(ctx, policy, func(ctx context.Context) error {
    return callExternalAPI(ctx)
})
```

### Qachon retry QILISH kerak
- Tarmoq xatolari (ulanish uzildi, timeout)
- `503 Service Unavailable`, `502 Bad Gateway`, `504 Gateway Timeout`, `500`
- `429 Too Many Requests` (kutib urinish)
- Baza: deadlock, "connection reset"

### Qachon retry QILMASLIK kerak
- `400 Bad Request` — so'rov buzuq, qayta yuborsak ham buzuq
- `401`, `403` — ruxsat yo'q
- `404 Not Found` — yo'q narsa paydo bo'lmaydi
- Validatsiya xatolari

Bizda bu `Permanent(err)` bilan belgilanadi:

```go
if resp.StatusCode == 404 {
    return Permanent(&HTTPStatusError{Code: 404}) // Retry darhol to'xtaydi
}
```

### ⚠️ Idempotentlik
**Idempotent** — bir necha marta bajarilsa ham natija **bir marta** bajarilgandek bo'ladi.

| Amal | Idempotent? | Retry xavfsizmi? |
|------|-------------|------------------|
| `GET /users/1` | ✅ | ✅ |
| `PUT /users/1 {...}` | ✅ (bir xil qiymatga o'rnatadi) | ✅ |
| `DELETE /users/1` | ✅ | ✅ |
| `POST /payments` | ❌ | ⚠️ **Ikki marta pul yechilishi mumkin!** |

Idempotent bo'lmagan amallarda **Idempotency-Key** ishlatiladi: mijoz har so'rovga noyob kalit qo'shadi, server takroriy kalitni ikkinchi marta bajarmaydi.

---

## 2. Exponential Backoff

```
delay = BaseDelay × Multiplier^(n-1),  lekin ≤ MaxDelay

n=1 → 100ms
n=2 → 200ms
n=3 → 400ms
n=4 → 800ms
n=5 → 1.6s
n=6 → 2s  (chegara)
```

**Nega oshib boradi?** Server qiynalayotgan bo'lsa, unga **dam berish** kerak. Doimiy 10ms bilan urinish — o'z serverimizni o'zimiz DDoS qilish.

**Nega `MaxDelay`?** Chegarasiz `2^20 × 100ms` = 29 soat kutish bo'lardi.

```go
d := float64(p.BaseDelay) * math.Pow(p.Multiplier, float64(n-1))
```
`time.Duration` — aslida `int64` (nanosoniyalar). Kasr ko'paytirish uchun `float64` ga o'tkazamiz, keyin qaytaramiz.

## 3. Jitter — tasodifiylik

**Thundering herd** (podaning bir vaqtda yugurishi): server 1 soniyaga o'chdi, 10 000 mijoz xato oldi.
Jitter'siz — hammasi **aynan** 100ms dan keyin, keyin **aynan** 200ms dan keyin... urinadi → server har safar yana yiqiladi.

```go
delay = rand.N(delay + 1) // "full jitter": [0, delay] oralig'ida tasodifiy
```

`math/rand/v2` (Go 1.22+):
- `rand.N(n)` — generic, `[0, n)` oralig'ida. `time.Duration` bilan to'g'ridan-to'g'ri ishlaydi.
- Avtomatik seed qilingan — `rand.Seed` kerak emas.
- Bu yerda `crypto/rand` **shart emas** — jitter xavfsizlik uchun emas.

## 4. Timeout — `time.Sleep` emas, `select`!

```go
// ❌ Sleep paytida ctx bekor qilinsa ham uxlab yotaveradi
time.Sleep(delay)

// ✅ qaysi biri birinchi bo'lsa — o'sha
timer := time.NewTimer(delay)
select {
case <-ctx.Done(): timer.Stop(); return ctx.Err()
case <-timer.C:
}
```

### Ikki darajali timeout
```go
client := &http.Client{Timeout: 2 * time.Second}               // BITTA urinish chegarasi
ctx, cancel := context.WithTimeout(ctx, 10*time.Second)         // BARCHA urinishlar chegarasi
```
⚠️ `http.DefaultClient` da **timeout yo'q** — server javob bermasa so'rov abadiy osilib qoladi. Doim o'z client'ingizni yarating.

## 5. Xatolarni o'rash — ikkita `%w`

```go
return fmt.Errorf("%w (%d urinish): %w", ErrRetriesExhausted, p.MaxAttempts, lastErr)
```
Go 1.20+ da bitta `Errorf` da bir nechta `%w` bo'lishi mumkin. Natija:
```go
errors.Is(err, ErrRetriesExhausted) // true
errors.Is(err, errBoom)             // true
```

---

## 6. Circuit Breaker — avtomatik o'chirgich

Retry **vaqtinchalik** xatolar uchun. Servis **butunlay** o'lgan bo'lsa-chi?
Har so'rov 5 marta × 2 soniya timeout = 10 soniya osilib qoladi. 1000 so'rov = server to'la osilgan goroutine'lar.

**Circuit breaker** ketma-ket xatolarni sanaydi va chegaradan keyin so'rovlarni **darhol** (0 ms) rad etadi.

```
         3 ta ketma-ket xato
CLOSED ─────────────────────► OPEN ◄────────────┐
  ▲   (hammasi o'tadi)          │ (hammasi rad)   │ sinov
  │                              │ 10s o'tdi       │ muvaffaqiyatsiz
  │     sinov muvaffaqiyatli     ▼                 │
  └─────────────────────── HALF-OPEN ─────────────┘
                          (faqat 1 sinov so'rovi)
```

| Holat | So'rovlar | Keyingi holat |
|-------|-----------|---------------|
| **Closed** | Hammasi o'tadi, xatolar sanaladi | N ketma-ket xato → Open |
| **Open** | Hammasi **darhol** rad (`ErrCircuitOpen`) | `openTimeout` o'tgach → Half-Open |
| **Half-Open** | Faqat **bitta** sinov so'rovi | Muvaffaqiyat → Closed, xato → Open |

### Foydasi
1. **Tez rad etish (fail fast)** — foydalanuvchi 10 soniya emas, darhol javob oladi (masalan keshdan yoki "keyinroq urinib ko'ring").
2. **Tiklanishga imkon** — o'lgan servisga yuk qo'shmaymiz.
3. **Kaskad yiqilishning oldini olish** — bitta servis butun tizimni "sudrab" ketmaydi.

### Go tushunchalari
```go
type State int
const (
    StateClosed State = iota // 0
    StateOpen                // 1
    StateHalfOpen            // 2
)
func (s State) String() string { ... } // fmt.Stringer — Println "open" deb chiqaradi
```
- `iota` — `const` blokida 0, 1, 2, ... avtomatik.
- `type State int` — yangi tur: `State` va `int` ni adashtirib yuborish qiyin.

### Mutex va sekin operatsiya
```go
func (cb *CircuitBreaker) Execute(op func() error) error {
    if err := cb.allow(); err != nil { return err } // qulf ichida
    err := op()                                      // QULFSIZ!
    cb.record(err)                                   // qulf ichida
    return err
}
```
`op` 10 soniya ishlashi mumkin. Agar qulf ushlab turilsa — **barcha** so'rovlar navbatda kutardi. Qulfni faqat holatni o'qish/yozish uchun qisqa vaqt ushlaymiz.

### Retry + Circuit Breaker birga
```go
Retry(ctx, policy, func(ctx context.Context) error {
    err := cb.Execute(func() error { return call(ctx) })
    if errors.Is(err, ErrCircuitOpen) {
        return Permanent(err) // breaker ochiq — qayta urinish befoyda
    }
    return err
})
```

---

## 7. `testing/synctest` — vaqtni boshqarish (Go 1.25+)

Retry testida 100ms + 200ms + 400ms kutish bor. Haqiqiy vaqtda test **sekin** va **beqaror** (CI server yuklangan bo'lsa).

```go
synctest.Test(t, func(t *testing.T) {
    start := time.Now()
    Retry(...)                         // ichida 300ms "kutadi"
    time.Since(start) == 300*time.Millisecond // ANIQ tenglik! Test esa ~0ms davom etadi
})
```

- Pufak (bubble) ichida **soxta soat**. Barcha goroutine'lar bloklanganda vaqt **darhol** oldinga suriladi.
- `time.Sleep`, `time.NewTimer`, `context.WithTimeout` — hammasi soxta vaqtda.
- `synctest.Wait()` — pufakdagi barcha goroutine'lar bloklanguncha kutadi (masalan, "sinov so'rovi ichkarida").
- Kun 35 da vaqtni `now func()` bilan boshqargan edik. `synctest` bilan kodni **o'zgartirmasdan** `time.Now` ni ham boshqarish mumkin.

---

## Muhim qoidalar

1. ✅ Faqat **vaqtinchalik** xatolarga va **idempotent** amallarga retry.
2. ✅ Exponential backoff + **jitter** + **MaxDelay**.
3. ✅ Doim **umumiy timeout** (`context`) — retry abadiy davom etmasin.
4. ✅ `http.Client{Timeout: ...}` — har doim.
5. ✅ Har qatlamda retry qilmang: A→B→C har biri 3 marta urinsa = **27** so'rov! Faqat bitta joyda (odatda eng tashqi).
6. ✅ Retry va breaker holatlarini **loglang/metrika** qiling (`OnRetry`, `OnStateChange`).
7. ❌ `for { if err == nil { break } }` — cheksiz retry yozmang.
8. ❌ `context.Canceled` ni breaker xatosi sifatida sanamang (mijoz o'zi bekor qildi — servis aybdor emas).

## Mashqlar

1. `FetchWithRetry` ga `Retry-After` header'ini qo'llab-quvvatlashni qo'shing (429/503 da server qancha kutishni aytadi).
2. Circuit breaker'ga `context.Canceled` xatolarini **sanamaslik** qoidasini qo'shing.
3. "Fallback" pattern: breaker ochiq bo'lsa, keshdagi eski qiymatni qaytaring (Kun 30).
4. Breaker'ni "ketma-ket xatolar" emas, "oxirgi 10 so'rovdan 50% xato" (sliding window) qoidasiga o'zgartiring.
5. `Retry` ni generic qiling: `RetryValue[T any](ctx, p, func(ctx) (T, error)) (T, error)` — closure o'zgaruvchisi kerak bo'lmaydi.

## Xulosa

- **Retry** — vaqtinchalik xatolar uchun; `Permanent` — befoyda bo'lsa to'xtatish.
- **Backoff** — har safar ko'proq kutish; **jitter** — mijozlarni vaqt bo'yicha sochish.
- **Timeout** — `select` + `ctx.Done()`, `time.Sleep` emas.
- **Circuit breaker** — o'lgan servisni "o'chirib qo'yish", tez rad etish, tiklanishga imkon.
- **synctest** — vaqtga bog'liq kodni tez va aniq test qilish.

### Keyingi qadam
Kun 37: **Event-Driven** — Pub/Sub event bus va background job queue (worker'lar, retry bilan).
