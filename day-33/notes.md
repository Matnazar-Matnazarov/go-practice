# Kun 33: Kengaytirilgan Testing (Mock, Stub, Fake, Fuzz, Golden, httptest)

## Kirish

Kun 18 da testlarning asoslarini o'rgandik: `go test`, table-driven testlar, benchmark, coverage.
Bugun **real loyihalarda** ishlatiladigan usullarni o'rganamiz:

- Tashqi narsalarga (email, vaqt, baza, tarmoq) bog'liq kodni qanday test qilish? → **Test double'lar**
- Biz o'ylab topmagan kirishlarni kim tekshiradi? → **Fuzz testing**
- Katta matnli natijani qanday tekshirish? → **Golden fayllar**
- HTTP handler'ni qanday test qilish? → **`net/http/httptest`**

## Fayllar

| Fayl | Nima bor |
|------|----------|
| `notifier.go` | `WelcomeService` — interfeyslar orqali email va vaqtga bog'langan servis |
| `notifier_test.go` | Stub, Spy, Fake, fixed clock; parallel table-driven testlar |
| `slug.go` / `slug_test.go` | `Slugify` funksiyasi va uning **fuzz** testi |
| `report.go` / `report_test.go` | Hisobot generatori va **golden file** testi, `t.TempDir`, `t.Cleanup` |
| `handler.go` / `handler_test.go` | HTTP handler, `httptest.NewRecorder` va `httptest.NewServer` |
| `testdata/report.golden` | Kutilgan hisobot matni |
| `code.go` | Hammasini ko'rsatuvchi demo |

Ishga tushirish:

```bash
cd day-33
go run .                 # demo
go test -v -race ./...   # barcha testlar
./run.sh                 # hammasi ketma-ket (fuzz ham)
```

---

## 1. Nega kod "test qilinadigan" bo'lishi kerak?

Quyidagi kodni ko'ring:

```go
func Welcome(u User) error {
    greeting := "Xayrli tong"
    if time.Now().Hour() >= 12 { greeting = "Xayrli kun" }
    return smtp.SendMail("smtp.gmail.com:587", auth, from, []string{u.Email}, msg)
}
```

Bu kodni test qilib **bo'lmaydi**:
1. Har test ishga tushganda **haqiqiy email** ketadi.
2. Natija **soatga bog'liq**: ertalab test o'tadi, kechqurun yiqiladi.
3. "SMTP server ishlamasa nima bo'ladi?" ni tekshirib bo'lmaydi.

### Yechim: Interfeys + Dependency Injection (DI)

```go
type EmailSender interface { Send(to, subject, body string) error }
type Clock interface       { Now() time.Time }

type WelcomeService struct {
    sender EmailSender // aniq tur emas, INTERFEYS
    clock  Clock
}

func NewWelcomeService(sender EmailSender, clock Clock) *WelcomeService { ... }
```

- Servis "email qanday yuborilishini" **bilmaydi** — faqat `Send` metodi borligini biladi.
- Production'da: `NewWelcomeService(SMTPSender{...}, realClock{})`
- Testda: `NewWelcomeService(&spySender{}, fixedClock{t: soat9})`

> 💡 **Go qoidasi:** "Accept interfaces, return structs" — funksiya **interfeys qabul qilsin**, **aniq tur qaytarsin**.
> Interfeysni **ishlatuvchi** tomonda e'lon qiling (bu yerda — servis yonida), yuboruvchi tomonda emas.

### Kichik interfeyslar

Go'da interfeyslar odatda **1–3 metodli** bo'ladi (`io.Reader`, `io.Writer`, `fmt.Stringer`).
Kichik interfeysni soxtalashtirish oson: `EmailSender` uchun bitta metod yozish kifoya.

---

## 2. Test Double turlari

"Test double" — haqiqiy bog'liqlik o'rniga testda ishlatiladigan "dublyor" (kinodagi kaskadyor kabi).

| Tur | Nima qiladi | Bizdagi misol |
|-----|-------------|---------------|
| **Dummy** | Faqat joyni to'ldiradi, ishlatilmaydi | `nil` yoki bo'sh struct |
| **Stub** | Oldindan belgilangan javob qaytaradi | `stubSender{err: errSMTP}` — doim xato |
| **Spy** | Chaqiruvlarni yozib oladi | `spySender.calls` — kimga, nima yuborildi |
| **Mock** | Kutilgan chaqiruvlarni oldindan belgilaydi va o'zi tekshiradi | (odatda `gomock`, `testify/mock` kutubxonalari) |
| **Fake** | Soddalashtirilgan, lekin **ishlaydigan** implementatsiya | `fakeOutbox` — xotiradagi pochta qutisi |

### Stub

```go
type stubSender struct{ err error }
func (s stubSender) Send(to, subject, body string) error { return s.err }
```
Savol: "Tashqi tizim xato bersa, mening kodim to'g'ri ishlaydimi?"

### Spy

```go
type spySender struct{ calls []sentMail }
func (s *spySender) Send(to, subject, body string) error {
    s.calls = append(s.calls, sentMail{to, subject, body})
    return nil
}
```
⚠️ **Pointer receiver** (`*spySender`) shart! Qiymat receiver bo'lsa, `append` **nusxaga** qo'shiladi va test hech narsa ko'rmaydi.

### Fake

`fakeOutbox` — `map` da xatlarni saqlaydi. Bir nechta goroutine yozishi mumkinligi uchun `sync.Mutex` bilan himoyalangan.
Real loyihalarda: xotiradagi baza (`map`), `httptest.Server`, vaqtinchalik fayl tizimi.

### Fixed clock (muzlatilgan vaqt)

```go
type fixedClock struct{ t time.Time }
func (f fixedClock) Now() time.Time { return f.t }
```
Endi "soat 11:59 da nima bo'ladi?" ni aniq tekshira olamiz. Bu **chegaraviy qiymatlar** (boundary) testi deyiladi:
11 → tong, 12 → kun, 17 → kun, 18 → kech.

### Compile-time assertion

```go
var _ EmailSender = (*spySender)(nil)
```
- `(*spySender)(nil)` — `*spySender` turidagi `nil` pointer.
- `_` ga yozish — qiymat saqlanmaydi, lekin kompilyator **tur mosligini tekshiradi**.
- Agar `Send` metodi o'chirilsa — **kod kompilyatsiya bo'lmaydi**. Xatoni test ishga tushmasdan oldin bilamiz.

---

## 3. Parallel testlar: `t.Parallel()`

```go
for _, tc := range tests {
    t.Run(tc.name, func(t *testing.T) {
        t.Parallel()
        ...
    })
}
```

- `t.Parallel()` — "bu test boshqa parallel testlar bilan bir vaqtda ishlashi mumkin".
- Testlar tezlashadi va **yashirin umumiy holat** (shared state) xatolari ochiladi.
- **Qoida:** har subtest o'z ma'lumotiga ega bo'lsin (bizda har biriga yangi `spy`).
- Go 1.22 dan oldin `tc := tc` yozish kerak edi. Go 1.22+ da tsikl o'zgaruvchisi **har aylanishda yangi** — endi shart emas.

## 4. Race detector: `-race`

```bash
go test -race ./...
```

- **Data race** — ikki goroutine bir xotiraga bir vaqtda murojaat qiladi va kamida bittasi yozadi.
- `-race` bayrog'i dasturni maxsus rejimda kompilyatsiya qiladi va bunday holatlarni **ishlash vaqtida** ushlaydi.
- `TestWelcome_Concurrent` ni oling: `fakeOutbox` dan `mu.Lock()` ni olib tashlang va `go test -race` ni ishga tushiring — `WARNING: DATA RACE` ko'rasiz.
- `sync.WaitGroup.Go(f)` (Go 1.25+) — `wg.Add(1)`, `go func(){ defer wg.Done(); f() }()` ning qisqa yozilishi.

⚠️ Goroutine ichida `t.Fatal`/`t.FailNow` **chaqirmang** — u faqat test goroutine'sini to'xtatadi. Uning o'rniga `t.Error` ishlating.

---

## 5. Fuzz Testing (Go 1.18+)

Oddiy testda **biz** misollarni o'ylab topamiz. Lekin biz o'ylamagan holatlar-chi? Bo'sh satr, emoji, `\x00`, 10 000 ta bo'shliq...
**Fuzzer** millionlab tasodifiy kirishlarni avtomatik yasaydi va kodni sindirishga urinadi.

```go
func FuzzSlugify(f *testing.F) {
    f.Add("Salom, Dunyo!")          // seed corpus — boshlang'ich misollar
    f.Fuzz(func(t *testing.T, in string) {
        got := Slugify(in)
        if strings.Contains(got, "--") { t.Fatalf(...) } // XOSSA tekshiruvi
    })
}
```

### Qoidalar
- Funksiya nomi `Fuzz` bilan boshlanadi, parametri `*testing.F`.
- `f.Add(...)` — seed qiymatlar. Turlari `f.Fuzz` dagi parametrlar bilan **bir xil** bo'lishi shart.
- Qo'llab-quvvatlanadigan turlar: `string`, `[]byte`, `int*`, `uint*`, `float*`, `bool`, `rune`, `byte`.

### Aniq javob emas — XOSSA tekshiriladi

Fuzzer tasodifiy kirish beradi, shuning uchun "kutilgan natija"ni bilmaymiz. Buning o'rniga **invariant**larni tekshiramiz:

1. Natijada faqat `a-z`, `0-9`, `-`.
2. Boshida/oxirida `-` yo'q.
3. `--` yo'q.
4. **Idempotentlik:** `Slugify(Slugify(x)) == Slugify(x)`.

Boshqa foydali xossalar: **round-trip** (`Decode(Encode(x)) == x`), "panic bo'lmasligi", "natija uzunligi ≤ kirish uzunligi".

### Buyruqlar

```bash
go test                                   # fuzz test faqat seed'lar bilan ishlaydi (oddiy test kabi)
go test -run='^$' -fuzz=FuzzSlugify       # cheksiz fuzzing (Ctrl+C bilan to'xtatiladi)
go test -fuzz=FuzzSlugify -fuzztime=30s   # 30 soniya
```

- `-run='^$'` — "hech qanday oddiy testni ishga tushirma" (regex hech narsaga mos kelmaydi).
- Xato topilsa — kirish `testdata/fuzz/FuzzSlugify/<hash>` fayliga yoziladi. Bu faylni **commit qiling**:
  endi u har `go test` da tekshiriladi (regression test).

---

## 6. Golden fayllar

Katta natijani (hisobot, HTML, JSON, CLI chiqishi) kod ichida yozish noqulay. Uni faylda saqlaymiz:

```go
var update = flag.Bool("update", false, "golden fayllarni yangilash")

func TestRenderReport(t *testing.T) {
    got := RenderReport(...)
    golden := filepath.Join("testdata", "report.golden")
    if *update { os.WriteFile(golden, []byte(got), 0o644) }
    want, _ := os.ReadFile(golden)
    if got != string(want) { t.Errorf(...) }
}
```

- `testdata/` — Go uchun **maxsus** papka: `go build` uni e'tiborsiz qoldiradi.
- Testlar **paket papkasidan** ishga tushadi, shuning uchun `"testdata/..."` nisbiy yo'li ishlaydi.
- Format ataylab o'zgarsa: `go test -run TestRenderReport -update`, keyin `git diff testdata/` bilan tekshiring.

---

## 7. `net/http/httptest`

### `httptest.NewRecorder` — tarmoqsiz, juda tez

```go
req := httptest.NewRequest(http.MethodGet, "/hello?name=Ali", nil)
rec := httptest.NewRecorder()
mux.ServeHTTP(rec, req)          // handler oddiy funksiya kabi chaqiriladi
rec.Code                          // status kodi
rec.Body.String()                 // javob tanasi
rec.Header().Get("Content-Type")  // header
```

### `httptest.NewServer` — haqiqiy HTTP

```go
srv := httptest.NewServer(newMux()) // 127.0.0.1:<tasodifiy port>
t.Cleanup(srv.Close)
resp, _ := srv.Client().Get(srv.URL + "/hello?name=Gopher")
```

Qachon qaysi biri?
- **Recorder** — handler mantiqini tekshirish (status, JSON, header). 95% holatlar.
- **Server** — HTTP **client** kodini, middleware zanjirini, TLS'ni, timeout'larni tekshirish.

💡 Router'ni alohida `newMux()` funksiyasida yarating — testlar **production dagi xuddi shu router**ni ishlatadi.

---

## 8. Foydali `testing` yordamchilari

| Funksiya | Vazifasi |
|----------|----------|
| `t.Helper()` | Yordamchi funksiyani belgilaydi: xato **chaqiruvchi** qatorda ko'rsatiladi |
| `t.Cleanup(f)` | Test tugagach `f` ni chaqiradi (`defer` ga o'xshash, lekin yordamchilardan ham ishlaydi) |
| `t.TempDir()` | Vaqtinchalik papka; test tugagach avtomatik o'chiriladi |
| `t.Context()` | Test tugashi bilan bekor qilinadigan `context` (Go 1.24+) |
| `t.Setenv(k, v)` | Muhit o'zgaruvchisini faqat shu test uchun o'rnatadi |
| `t.Skip(...)` | Testni o'tkazib yuboradi |
| `testing.Short()` | `-short` bayrog'i berilganmi? (sekin testlarni o'tkazish uchun) |
| `t.Parallel()` | Parallel ishlashga ruxsat |

## 9. Coverage

```bash
go test -cover ./...                        # foizni ko'rsatadi
go test -coverprofile=cover.out ./...       # batafsil profil
go tool cover -html=cover.out               # brauzerda: yashil — tekshirilgan, qizil — yo'q
```

⚠️ 100% coverage ≠ xatosiz kod. Coverage "qaysi qatorlar **ishga tushdi**" ni ko'rsatadi, "to'g'ri **tekshirildi**" ni emas.

---

## 10. Muhim qoidalar (Best Practices)

1. ✅ Tashqi bog'liqliklarni **interfeys** orqali bering (DI).
2. ✅ Interfeyslar **kichik** va **ishlatuvchi tomonda** bo'lsin.
3. ✅ `time.Now()`, `rand`, tarmoqni to'g'ridan-to'g'ri chaqirmang — ularni ham "inject" qiling.
4. ✅ Har test **mustaqil**: umumiy global holat yo'q, tartibga bog'liq emas.
5. ✅ `go test -race` ni CI da doim yoqing.
6. ✅ Xato yo'llarini ham test qiling (`errors.Is` bilan).
7. ✅ Xato xabarlari aniq bo'lsin: `got X, want Y` formati.
8. ❌ Hamma narsani mock qilmang — sof funksiyalarni to'g'ridan-to'g'ri test qiling.
9. ❌ Implementatsiya tafsilotlarini emas, **xulq-atvorni** (behavior) test qiling.

## Mashqlar

1. `fakeOutbox` dan `mu.Lock()` ni olib tashlab, `go test -race` ni ishga tushiring. Nima ko'rdingiz?
2. `Slugify` ga xato kiriting (masalan oxiridagi `-` ni olib tashlamaslik) va fuzzer uni qancha vaqtda topishini kuzating.
3. `RenderReport` formatini o'zgartiring, testning yiqilishini ko'ring, keyin `-update` bilan yangilang.
4. `helloHandler` ga `lang` parametri qo'shing (`uz`/`en`) va table-driven testga holatlar qo'shing.
5. `Clock` o'rniga `func() time.Time` funksiya turini ishlating. Qaysi biri qulayroq?

## Xulosa

- **Interfeys + DI** = test qilinadigan kod.
- **Stub** — javob beradi, **Spy** — yozib oladi, **Fake** — soddalashtirilgan ishlaydigan nusxa.
- **Fuzz** — xossalarni tasodifiy kirishlar bilan tekshiradi.
- **Golden** — katta natijani fayl bilan solishtiradi.
- **httptest** — HTTP'ni tarmoqsiz yoki vaqtinchalik server bilan test qiladi.

### Keyingi qadam
Kun 34: **Clean Architecture** — REST API ni qatlamlarga (handler → service → repository) ajratish.
Bugungi DI va interfeyslar u yerda asosiy qurol bo'ladi.
