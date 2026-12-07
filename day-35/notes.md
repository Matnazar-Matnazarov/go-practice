# Kun 35: Authentication — Parol hash'lash, JWT va Auth Middleware

## Kirish

Deyarli har bir backend'da savol bor: **"Bu so'rovni kim yubordi va unga ruxsat bormi?"**

- **Autentifikatsiya (Authentication, AuthN)** — *"Sen kimsan?"* Login + parol → isbot (token).
- **Avtorizatsiya (Authorization, AuthZ)** — *"Senga bu ishni qilishga ruxsat bormi?"* Token ichidagi rol tekshiriladi.

Bugun uchala qismni ham **standart kutubxona bilan, noldan** yozamiz:
1. Parollarni xavfsiz saqlash — **PBKDF2** (`crypto/pbkdf2`, Go 1.24+).
2. Token — **JWT HS256** (`crypto/hmac`, `encoding/base64`).
3. HTTP **middleware** — `RequireAuth`, `RequireRole`, `context` orqali ma'lumot uzatish.

## Fayllar

| Fayl | Nima bor |
|------|----------|
| `password.go` | `PasswordHasher.Hash`, `VerifyPassword` — salt, iteratsiya, constant-time solishtirish |
| `jwt.go` | `TokenManager.Issue`, `Parse` — JWT ni qo'lda yasash va tekshirish |
| `auth.go` | `UserStore`, `/register`, `/login`, `/me`, `/admin`, middleware'lar |
| `code.go` | Demo: hash, token ichini ko'rish, soxtalashtirish urinishi, to'liq HTTP oqim |
| `*_test.go` | Hujum ssenariylari, eskirgan token, user enumeration, 401/403 |

```bash
cd day-35
go run .
go test -v -race ./...
JWT_SECRET="$(openssl rand -base64 32)" go run .   # o'z kalitingiz bilan
```

---

## 1. Parollarni qanday saqlash KERAK EMAS

| Usul | Muammo |
|------|--------|
| Ochiq matn: `"12345"` | Baza o'g'irlansa — barcha parollar ochiq. Odamlar bir parolni ko'p joyda ishlatadi! |
| Shifrlash (AES) | Kalit ham serverda — baza bilan birga o'g'irlanadi va hamma parol ochiladi |
| `md5(parol)`, `sha256(parol)` | Juda **tez**: GPU sekundiga milliardlab parolni sinaydi. Bir xil parol = bir xil hash |

## 2. To'g'ri usul: sekin hash + salt

```go
salt := make([]byte, 16)
rand.Read(salt)                                          // crypto/rand!
key, _ := pbkdf2.Key(sha256.New, password, salt, 600_000, 32)
// saqlanadi: "pbkdf2-sha256$600000$<salt>$<key>"
```

### Salt (tuz)
- Har foydalanuvchi uchun **tasodifiy** 16 bayt.
- Bir xil parol → **har xil** hash. Hujumchi oldindan hisoblangan jadvallardan (rainbow table) foydalana olmaydi.
- Salt **maxfiy emas** — hash bilan yonma-yon saqlanadi.

### Iteratsiyalar (work factor)
- PBKDF2 hash'ni **600 000 marta** takrorlaydi → bitta tekshiruv ~0.1–0.3 soniya.
- Foydalanuvchi uchun sezilmaydi (login sekundiga bir marta), **hujumchi uchun** milliard marta sekinroq.
- Kompyuterlar tezlashgan sari iteratsiyani **oshiring**. Iteratsiya hash satrida saqlangani uchun eski hash'lar ishlayveradi.

```bash
go test -run='^$' -bench=Hash -benchtime=3x    # bitta hash qancha vaqt olishini ko'ring
```

### Algoritm tanlash
| Algoritm | Izoh |
|----------|------|
| **Argon2id** | Eng zamonaviy tavsiya (`golang.org/x/crypto/argon2`) — xotira ham talab qiladi |
| **bcrypt** | Juda keng tarqalgan (`golang.org/x/crypto/bcrypt`), oddiy API |
| **scrypt** | Xotira talab qiladi |
| **PBKDF2** | Standart kutubxonada bor, FIPS tasdiqlangan; 600k+ iteratsiya bilan OWASP qabul qiladi |

### `crypto/rand` vs `math/rand`
- `math/rand` — **taxmin qilinadigan** (o'yinlar, simulyatsiya uchun).
- `crypto/rand` — **kriptografik xavfsiz** (salt, token, kalit, parol uchun). Xavfsizlikka oid har joyda faqat shu!

## 3. Timing attack va `subtle.ConstantTimeCompare`

```go
bytes.Equal(a, b)                    // ❌ birinchi farqda TO'XTAYDI
subtle.ConstantTimeCompare(a, b) == 1 // ✅ doim BIR XIL vaqt
hmac.Equal(a, b)                      // ✅ HMAC imzolari uchun
```

Agar solishtirish birinchi farq qiladigan baytda to'xtasa, javob vaqti "nechta bayt to'g'ri" ekanini oshkor qiladi.
Hujumchi millionlab so'rov yuborib, vaqtni o'lchab, imzoni **bayt-baytlab topishi** mumkin.

---

## 4. JWT (JSON Web Token)

```
eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJhbGkiLCJyb2xlIjoidXNlciJ9.ADHbaZdIr0TE...
└──────────── header ───────────────┘ └──────────── payload ───────────────┘ └─ imzo ─┘
```

| Qism | Ichida | Kodlash |
|------|--------|---------|
| Header | `{"alg":"HS256","typ":"JWT"}` | base64url |
| Payload | `{"sub":"ali","role":"user","iat":...,"exp":...}` | base64url |
| Signature | `HMAC-SHA256(header + "." + payload, secret)` | base64url |

### ⚠️ JWT SHIFRLANMAGAN!
`go run .` chiqishiga qarang — payload'ni **har kim** o'qiy oladi (jwt.io saytida ham).
Imzo faqat **"o'zgartirilmagan"** ekanini kafolatlaydi. Payload'ga parol, karta raqami, maxfiy ma'lumot **qo'ymang**.

### Standart claim'lar (RFC 7519)
| Claim | Ma'nosi |
|-------|---------|
| `sub` | Subject — kim haqida (user ID) |
| `exp` | Expiration — qachon tugaydi (Unix soniya) |
| `iat` | Issued At — qachon berilgan |
| `iss` | Issuer — kim bergan |
| `aud` | Audience — kim uchun |

### Tekshirish tartibi (`Parse`)
1. **3 qism** bormi?
2. **Header**: `alg` aynan `HS256`mi? (`alg: none` hujumi!)
3. **Imzo**: o'zimiz hisoblagan imzo bilan `hmac.Equal`.
4. Imzo to'g'ri bo'lsagina **payload'ga ishonamiz**.
5. **`exp`**: muddati o'tmaganmi?

### `alg: none` hujumi
Ba'zi eski kutubxonalar header'dagi `alg` ga **ishonardi**. Hujumchi `{"alg":"none"}` yozib, imzosiz token yuborardi — va server uni qabul qilardi!
**Qoida:** algoritmni **server belgilaydi**, tokendagi header'ga ishonmang.

### Kalit
- **Kamida 32 bayt** tasodifiy kalit (`openssl rand -base64 32`).
- **Kodda saqlamang** — muhit o'zgaruvchisi yoki secret manager (Kun 26).
- Kalit o'g'irlansa — hujumchi istalgan foydalanuvchi nomidan token yasay oladi.

### TTL va chiqish (logout)
- JWT **stateless** — server tokenlarni eslab qolmaydi. Shuning uchun uni "bekor qilish" qiyin.
- Yechim: **qisqa** access token (5–15 daqiqa) + uzoq **refresh token** (bazada saqlanadi, bekor qilish mumkin).

### Production'da
O'rganish uchun qo'lda yozdik. Haqiqiy loyihada tekshirilgan kutubxona ishlating:
`github.com/golang-jwt/jwt/v5` — `jwt.WithValidMethods([]string{"HS256"})` bilan.

---

## 5. Login'dagi nozik xavfsizlik joylari

### User enumeration
```
❌ "Bunday foydalanuvchi yo'q"   /   "Parol noto'g'ri"
✅ "Login yoki parol noto'g'ri"  (ikkala holatda ham)
```
Aks holda hujumchi qaysi loginlar **mavjudligini** bilib oladi va faqat ularga hujum qiladi.

### Timing orqali enumeration
Xabar bir xil bo'lsa ham, **vaqt** farq qilishi mumkin: topilmasa 0 ms, topilsa (hash) 300 ms.
Yechim — foydalanuvchi topilmasa ham **soxta hash** bilan tekshiruv bajarish:

```go
hash := s.dummyHash
if found { hash = u.PasswordHash }
valid, err := VerifyPassword(c.Password, hash) // doim bir xil vaqt
```

---

## 6. Middleware va `context`

```go
mux.Handle("GET /me",    s.RequireAuth(http.HandlerFunc(s.me)))
mux.Handle("GET /admin", s.RequireAuth(RequireRole("admin", http.HandlerFunc(s.admin))))
```

So'rov oqimi:
```
so'rov → RequireAuth → RequireRole → admin handler
            │ token yo'q/yaroqsiz → 401
                          │ role mos emas → 403
```

### `Authorization: Bearer <token>`
```go
token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
```
`strings.CutPrefix` (Go 1.20+) — prefiks bo'lsa uni olib tashlab, `true` qaytaradi.

### Ma'lumotni handler'ga uzatish
```go
type ctxKey struct{}                                         // o'z kalit turimiz
ctx := context.WithValue(r.Context(), ctxKey{}, claims)      // qo'shish
next.ServeHTTP(w, r.WithContext(ctx))                        // yangi context bilan uzatish
c, ok := r.Context().Value(ctxKey{}).(Claims)                // olish (type assertion)
```

- **Nega `string` kalit emas?** Ikki paket ikkalasi ham `"user"` kalitini ishlatsa — **to'qnashadi**.
  Eksport qilinmagan tur (`ctxKey struct{}`) — boshqa hech kim aynan shu kalitni yarata olmaydi.
- `context.WithValue` faqat **so'rovga oid** ma'lumot uchun (user, request ID, trace). Funksiya parametrlari o'rniga **ishlatmang**.

### 401 vs 403
| Kod | Ma'nosi | Qachon |
|-----|---------|--------|
| **401 Unauthorized** | "Kimligingni bilmayman" | Token yo'q, soxta, eskirgan |
| **403 Forbidden** | "Bilaman, lekin ruxsat yo'q" | `user` roli `/admin` ga kirmoqchi |

401 javobida `WWW-Authenticate` header'i bo'lishi kerak (HTTP standarti).

---

## 7. Testlar nimani tekshiradi?

| Test | Nima |
|------|------|
| `TestHash_UniqueSalt` | Bir xil parol — har xil hash |
| `TestVerify_OldIterationsStillWork` | Iteratsiya o'zgarsa eski hash'lar ishlaydi |
| `TestParse_Expired` | Vaqtni **suramiz** (`now` pointer) — `time.Sleep` siz! |
| `TestParse_Attacks` | Boshqa kalit, o'zgartirilgan payload, `alg:none`, buzuq base64 |
| `TestLogin_SameError...` | Noma'lum login va xato parol — **bir xil** javob |
| `TestProtectedRoutes` | 401 (tokensiz/soxta/eskirgan), 403, 200 |
| `TestPasswordNotStoredInPlainText` | Omborda ochiq parol yo'q |

💡 Testlarda `PasswordHasher{Iterations: 1000}` — **tez** ishlashi uchun. Mantiq bir xil.

---

## Muhim qoidalar (Xavfsizlik)

1. ✅ Parol — faqat **sekin hash + salt** (Argon2id / bcrypt / scrypt / PBKDF2 600k+).
2. ✅ Tasodifiylik — faqat **`crypto/rand`**.
3. ✅ Maxfiy qiymatlarni solishtirish — **constant-time** (`subtle`, `hmac.Equal`).
4. ✅ JWT algoritmini **server** belgilaydi; kalit ≥ 32 bayt, kodda emas.
5. ✅ Access token — **qisqa** muddatli.
6. ✅ Login xatosi — **bitta umumiy** xabar.
7. ✅ Faqat **HTTPS** orqali — aks holda token va parol tarmoqda ochiq ketadi.
8. ❌ JWT payload'ga maxfiy ma'lumot qo'ymang.
9. ❌ Kriptografiyani production'da o'zingiz yozmang — tekshirilgan kutubxonalardan foydalaning (bu kun — tushunish uchun).

## Mashqlar

1. `iss` (issuer) claim qo'shing va `Parse` da tekshiring.
2. Refresh token: `/refresh` endpoint — eski (lekin hali yaroqli) refresh token evaziga yangi access token.
3. Login'ga Kun 31 dagi **rate limiter** qo'shing — parol tanlash (brute force) hujumidan himoya.
4. `golang.org/x/crypto/bcrypt` bilan `BcryptHasher` yozing. `PasswordHasher` ni interfeysga aylantiring.
5. `code.go` dagi demo kabi, **boshqa kalit** bilan imzolangan tokenni `/me` ga yuboring — nima bo'ladi?

## Xulosa

- **Parol** → PBKDF2(salt, 600k) → bazaga faqat hash.
- **JWT** = base64(header).base64(payload).HMAC — imzolangan, lekin **shifrlanmagan**.
- **Middleware** tokenni tekshiradi va `context` orqali handler'ga uzatadi.
- **401** — kimligi noma'lum, **403** — ruxsat yo'q.

### Keyingi qadam
Kun 36: **Resilience Patterns** — tashqi servis ishlamay qolganda: retry, exponential backoff, circuit breaker.
