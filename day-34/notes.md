# Kun 34: Clean Architecture — REST API ni qatlamlarga ajratish

## Kirish

Kun 20–22 da HTTP server yozdik: hamma narsa bitta faylda edi — handler JSON ni ham o'qiydi,
qoidani ham tekshiradi, map'ga ham yozadi. Kichik dastur uchun bu normal.
Lekin loyiha o'sganda **muammolar** boshlanadi:

- PostgreSQL ga o'tmoqchimiz → **barcha** handler'larni qayta yozish kerak.
- CLI yoki gRPC qo'shmoqchimiz → biznes qoidalar handler ichida "qamalib qolgan".
- Test yozish qiyin → har test uchun HTTP so'rov yasash kerak.

**Yechim — qatlamlarga ajratish** (Layered / Clean / Hexagonal Architecture).

## Fayllar

```
day-34/
├── code.go                          → composition root: hamma qatlamni ulash + server
├── go.mod                           → module day-34
└── internal/                        → faqat shu modul ichidan import qilsa bo'ladigan paketlar
    ├── domain/book.go               → Book entity, Validate(), ErrNotFound, ValidationError
    ├── repository/memory.go         → MemoryBookRepository (map + RWMutex)
    ├── service/book.go              → BookService: biznes mantiq, BookRepository interfeysi
    └── httpapi/
        ├── handler.go               → HTTP handler'lar, routing, xato xaritasi, log middleware
        └── json.go                  → decodeJSON / writeJSON yordamchilari
```

Ishga tushirish:

```bash
cd day-34
go test -race ./...     # barcha qatlamlar testi
go run .                # server :8080 da
```

---

## 1. Qatlamlar va ularning vazifasi

```
  HTTP so'rov
      │
      ▼
┌─────────────┐   JSON ↔ struct, status kodlar, URL parametrlar
│   httpapi   │   "Qanday YETKAZAMIZ?"
└──────┬──────┘
       │ BookService interfeysi
       ▼
┌─────────────┐   validatsiya, tozalash, filtrlash, tartiblash, CreatedAt
│   service   │   "NIMA qilamiz?" (biznes qoidalar)
└──────┬──────┘
       │ BookRepository interfeysi
       ▼
┌─────────────┐   map / PostgreSQL / Redis
│ repository  │   "QAYERDA saqlaymiz?"
└─────────────┘

        domain — hamma qatlamlar ishlatadigan Book turi va qoidalar (hech narsaga bog'liq emas)
```

| Qatlam | Biladi | Bilmaydi |
|--------|--------|----------|
| **domain** | Kitob nima, qanday qoidalari bor | HTTP, JSON, baza — hech narsani |
| **repository** | Qanday saqlash, qanday topish | HTTP, biznes qoidalar |
| **service** | Biznes qoidalar, qachon nima saqlanadi | HTTP, ma'lumot QAYERDA saqlanishi |
| **httpapi** | HTTP, JSON, status kodlar | Ma'lumot qayerda saqlanishi |

### Bog'liqlik qoidasi (Dependency Rule)

**Bog'liqliklar faqat ICHKARIGA qarab yo'naladi.**
`httpapi` → `service` → `domain`. Hech qachon teskari emas: `domain` `httpapi` ni import qilmaydi.

Tekshirib ko'ring:
```bash
go list -f '{{.ImportPath}}: {{.Imports}}' ./internal/...
```
`service` paketi `repository` ni **import qilmaydi** — faqat o'zining `BookRepository` interfeysini biladi.

---

## 2. Domain qatlami

```go
type Book struct {
    ID        int64
    Title     string
    Author    string
    Year      int
    CreatedAt time.Time
}

func (b Book) Validate() error { ... }
```

- **JSON teglari yo'q.** JSON — transport tafsiloti. Domain toza qoladi.
- **Qoidalar domain'da.** "Yil 1450–2100 oralig'ida" — bu kitob haqidagi qoida, HTTP haqida emas.
- `len("ö") == 2` (bayt), `utf8.RuneCountInString("ö") == 1` (harf). Foydalanuvchi uchun **harflar** soni muhim.

### Xato turlari

```go
var ErrNotFound = errors.New("topilmadi")       // sentinel xato — errors.Is bilan tekshiriladi

type ValidationError struct{ Field, Message string } // maxsus xato TURI — errors.As bilan olinadi
func (e *ValidationError) Error() string { ... }
```

| Usul | Qachon | Tekshirish |
|------|--------|------------|
| Sentinel (`var ErrX = errors.New`) | Faqat "qaysi xato" muhim | `errors.Is(err, ErrX)` |
| Xato turi (`type XError struct`) | Qo'shimcha ma'lumot kerak (maydon, kod) | `errors.As(err, &xErr)` |

---

## 3. Repository qatlami

```go
type MemoryBookRepository struct {
    mu     sync.RWMutex
    books  map[int64]domain.Book
    nextID int64
}
```

- `sync.RWMutex` — **ko'p o'quvchi** (`RLock`) yoki **bitta yozuvchi** (`Lock`). HTTP server har so'rovni alohida goroutine'da ishlaydi, shuning uchun himoya **shart**.
- **Qiymat** (`domain.Book`) qaytaramiz, pointer emas → chaqiruvchi nusxani o'zgartirsa, map'dagi asl qiymat buzilmaydi.
- Har metod boshida `ctx.Err()` — so'rov bekor qilingan bo'lsa ishni boshlamaymiz.
- `List` tartibni kafolatlamaydi — bu **saqlash** tafsiloti. Tartiblash — service ishi.

Ertaga PostgreSQL kerak bo'lsa: `PostgresBookRepository` yozamiz (xuddi shu 5 metod) va `code.go` da **bitta qatorni** almashtiramiz. Service va handler o'zgarmaydi.

---

## 4. Service qatlami

### Interfeys ishlatuvchi tomonda

```go
// service/book.go
type BookRepository interface {
    Create(ctx context.Context, b domain.Book) (domain.Book, error)
    GetByID(ctx context.Context, id int64) (domain.Book, error)
    ...
}
```

Java/C# da interfeys odatda implementatsiya yonida bo'ladi. **Go'da teskari**: interfeysni **kerak bo'lgan joyda** e'lon qiling.
Go interfeyslari **yashirin** bajariladi (`implements` yo'q), shuning uchun `MemoryBookRepository` `service` paketini bilmasa ham, uning interfeysini bajaradi.

### Input DTO

```go
type BookInput struct { Title, Author string; Year int }
```
Mijoz `ID` yoki `CreatedAt` ni o'zi **bera olmasligi** kerak. Shuning uchun service `domain.Book` emas, faqat ruxsat etilgan maydonli `BookInput` qabul qiladi.

### Vaqt — funksiya sifatida

```go
type BookService struct {
    repo BookRepository
    now  func() time.Time // production: time.Now, testda: fixedNow
}
svc := service.NewBookService(repo, time.Now) // time.Now — qavssiz! Funksiyaning o'zi uzatiladi
```

Kun 33 da `Clock` interfeysi ishlatgan edik. Bitta metodli interfeys o'rniga **funksiya turi** ham ishlatsa bo'ladi — qisqaroq.

### Xatolarni o'rash

```go
return domain.Book{}, fmt.Errorf("update book %d: %w", id, err)
```
- `%w` — asl xatoni saqlaydi → handler `errors.Is(err, domain.ErrNotFound)` bilan baribir topadi.
- Kontekst qo'shiladi → logda `update book 42: topilmadi` — qayerda nima bo'lgani aniq.

### `slices` va `cmp` paketlari (Go 1.21+)

```go
slices.SortFunc(all, func(a, b domain.Book) int { return cmp.Compare(a.ID, b.ID) })
all = slices.DeleteFunc(all, func(b domain.Book) bool { return !strings.EqualFold(b.Author, author) })
```

---

## 5. HTTP (transport) qatlami

### Go 1.22+ routing

```go
mux.HandleFunc("GET /books", h.listBooks)
mux.HandleFunc("POST /books", h.createBook)
mux.HandleFunc("GET /books/{id}", h.getBook)
id := r.PathValue("id") // "/books/42" => "42"
```
- Metod naqshda: boshqa metod kelsa router o'zi **405 Method Not Allowed** qaytaradi.
- `{id}` — wildcard. Tashqi router kutubxonasi (gorilla/mux, chi) endi ko'p holatda shart emas.

### Request/Response DTO

`bookRequest` va `bookResponse` — **API shartnomasi**. Domain'da maydon nomini o'zgartirsak, API mijozlari buzilmaydi.

### Xavfsiz JSON o'qish (`decodeJSON`)

| Himoya | Kod | Nimadan |
|--------|-----|---------|
| Hajm chegarasi | `http.MaxBytesReader(w, r.Body, 1<<20)` | 10 GB tana bilan xotirani to'ldirish |
| Noma'lum maydonlar | `dec.DisallowUnknownFields()` | `"titel"` kabi xatolar jim o'tib ketishi |
| Bitta qiymat | ikkinchi `Decode` → `io.EOF` | `{"a":1}{"b":2}` |
| Aniq xabar | `errors.As(err, &syntaxErr)` | Mijoz nima xato ekanini tushunmasligi |

### Xato xaritasi — BITTA joyda

```go
switch {
case errors.As(err, &vErr):              → 422 Unprocessable Entity + field
case errors.Is(err, domain.ErrNotFound): → 404 Not Found
default:                                 → 500 + LOGGA yozish
}
```

⚠️ **Xavfsizlik:** 500 xatoda ichki tafsilot (SQL so'rov, parol, fayl yo'li) **mijozga yuborilmaydi**, faqat logga yoziladi. `TestBooksAPI_InternalErrorHidesDetails` buni tekshiradi.

### REST status kodlari

| Amal | Muvaffaqiyat | Odatiy xatolar |
|------|--------------|----------------|
| `GET /books` | 200 OK | — |
| `POST /books` | **201 Created** + `Location` header | 400, 422 |
| `GET /books/{id}` | 200 OK | 400, 404 |
| `PUT /books/{id}` | 200 OK | 400, 404, 422 |
| `DELETE /books/{id}` | **204 No Content** | 400, 404 |

- **400 Bad Request** — so'rov **shakli** buzuq (JSON xato, id son emas).
- **422 Unprocessable Entity** — shakl to'g'ri, lekin **qiymat** qoidaga mos emas (yil = 3000).

### Middleware: ResponseWriter'ni o'rash

```go
type statusRecorder struct {
    http.ResponseWriter // embedding — barcha metodlar "meros"
    status int
}
func (s *statusRecorder) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }
```
`http.ResponseWriter` status kodni qaytarmaydi. Uni bilish uchun **o'rab olamiz** va faqat `WriteHeader` ni qayta yozamiz.

---

## 6. Composition Root (`code.go`)

```go
repo := repository.NewMemoryBookRepository()
svc  := service.NewBookService(repo, time.Now)
h    := httpapi.New(svc, logger)
```

- Barcha bog'lanishlar **faqat shu yerda**. Boshqa hech bir paket "kim kimni ishlatishini" hal qilmaydi.
- Bu — **qo'lda Dependency Injection**. Go'da odatda framework (Spring kabi) ishlatilmaydi: oddiy konstruktorlar yetarli.

### Production uchun `http.Server` sozlamalari

```go
srv := &http.Server{
    ReadHeaderTimeout: 5 * time.Second,  // Slowloris hujumidan himoya
    ReadTimeout:       10 * time.Second,
    WriteTimeout:      10 * time.Second,
    IdleTimeout:       60 * time.Second,
}
```
`http.ListenAndServe(":8080", h)` da **hech qanday timeout yo'q** — sekin mijozlar ulanishlarni abadiy band qilishi mumkin.

### `main` → `run() error`

```go
func main() { if err := run(); err != nil { slog.Error(...); os.Exit(1) } }
```
- `os.Exit` **defer'larni bajarmaydi** — shuning uchun u faqat `main` da, `run` tugagandan keyin.
- `run()` oddiy funksiya: xatoni `return` bilan qaytaradi, defer'lar to'g'ri ishlaydi.

---

## 7. `internal/` papkasi

`internal/` ichidagi paketlarni **faqat shu modul** (yoki internal'ning ota papkasi) import qila oladi.
Boshqa loyiha `day-34/internal/service` ni import qilmoqchi bo'lsa — **kompilyator rad etadi**.
Bu "ichki" kodni tashqi foydalanuvchilardan himoya qiladi: uni bemalol o'zgartirish mumkin.

---

## 8. Qatlamlarni test qilish

| Qatlam | Test turi | Nimalar ishlatiladi |
|--------|-----------|---------------------|
| domain | Sof unit test | Table-driven, `errors.As` |
| repository | Unit + concurrency | `-race`, 100 goroutine, bekor qilingan context |
| service | Unit | Haqiqiy memory repo + `failingRepo` stub, `fixedNow` |
| httpapi | Integratsion | `httptest.NewRecorder`, haqiqiy service, `brokenService` stub |

### Interfeys embedding bilan qisman stub

```go
type brokenService struct{ BookService } // interfeysni embedding — barcha metodlar "bor"
func (brokenService) List(...) (...) { return nil, errors.New("...") } // faqat keraklisini yozamiz
```
⚠️ Yozilmagan metod chaqirilsa — `nil` interfeys sababli **panic**. Faqat testda, faqat aniq bilganda ishlating.

---

## 9. Sinab ko'rish (curl)

```bash
curl localhost:8080/books
curl "localhost:8080/books?author=abdulla%20qodiriy"
curl -i -X POST localhost:8080/books -d '{"title":"Sarob","author":"Abdulla Qahhor","year":1937}'
curl localhost:8080/books/4
curl -X PUT localhost:8080/books/4 -d '{"title":"Sarob (2-nashr)","author":"Abdulla Qahhor","year":1950}'
curl -i -X DELETE localhost:8080/books/4
curl -X POST localhost:8080/books -d '{"title":"","author":"x","year":3000}'   # 422
curl -X POST localhost:8080/books -d '{"titel":"x"}'                           # 400 unknown field
```

---

## Muhim qoidalar

1. ✅ Domain hech narsaga bog'liq bo'lmasin.
2. ✅ Interfeyslarni **ishlatuvchi** paketda e'lon qiling, kichik saqlang.
3. ✅ Bog'liqliklarni **konstruktor** orqali bering, global o'zgaruvchilar orqali emas.
4. ✅ Xatoni `%w` bilan o'rang, HTTP qatlamida **bir joyda** status kodga aylantiring.
5. ✅ Ichki xato tafsilotlarini mijozga ko'rsatmang.
6. ✅ `http.Server` timeout'larini doim sozlang.
7. ❌ Kichik dastur uchun ortiqcha qatlam yaratmang. 100 qatorli CLI ga 4 qatlam kerak emas.
8. ❌ `utils`, `common`, `helpers` kabi "hamma narsa" paketlaridan qoching — paket nomi **nima qilishini** aytsin.

## Mashqlar

1. `GET /books?sort=year` qo'shing (qaysi qatlamda bo'lishi kerak?).
2. `PATCH /books/{id}` — faqat berilgan maydonlarni yangilash (`*string` pointer maydonlar bilan).
3. Kun 23 dagi SQLite bilan `SQLiteBookRepository` yozing va `code.go` da almashtiring. Service testlari o'zgardimi?
4. Sahifalash (pagination): `?limit=10&offset=20`. `listResponse` ga `total` qo'shing.
5. `go list -deps ./internal/domain` — domain qaysi paketlarga bog'liq? `net/http` bormi?

## Xulosa

- **domain** — nima; **service** — qoidalar; **repository** — saqlash; **httpapi** — yetkazish.
- Interfeyslar qatlamlarni **ajratadi**, `code.go` ularni **ulaydi**.
- Har qatlamni alohida, tez test qilish mumkin.

### Keyingi qadam
Kun 35: **Authentication** — parollarni xavfsiz saqlash (PBKDF2), JWT token va auth middleware.
