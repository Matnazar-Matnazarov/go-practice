# Kun 39: Zamonaviy Go — Iteratorlar, `slices`, `maps`, `cmp`, `min`/`max`/`clear`

## Kirish

Go har 6 oyda yangi versiya chiqaradi. So'nggi versiyalarda kundalik kodni ancha soddalashtiradigan imkoniyatlar qo'shildi:

| Versiya | Nima qo'shildi |
|---------|----------------|
| 1.21 | `slices`, `maps`, `cmp` paketlari; `min`, `max`, `clear` builtin'lari |
| 1.22 | `for i := range 10`; tsikl o'zgaruvchisi har aylanishda **yangi**; `math/rand/v2`; `cmp.Or` |
| 1.23 | **Iteratorlar**: range-over-func, `iter` paketi; `slices.All/Values/Collect/Sorted/Chunk`, `maps.Keys/All` |
| 1.24 | `strings.Lines/SplitSeq/FieldsSeq`, `b.Loop()`, `t.Context()`, `crypto/pbkdf2` |
| 1.25 | `testing/synctest`, `sync.WaitGroup.Go` |

Bugun asosiy mavzu — **iteratorlar**.

## Fayllar

| Fayl | Nima bor |
|------|----------|
| `iterators.go` | `Countdown`, cheksiz `Fibonacci`, generic `Filter`/`Map`/`Take`/`Enumerate`, `Zip` (`iter.Pull`) |
| `tree.go` | Generic BST (`cmp.Ordered`) — rekursiv aylanish iterator bilan, `**node` usuli |
| `stdlib.go` | `TopWords` (`FieldsSeq`, `maps.All`, `cmp.Or`), `SortedKeys`, `ReadLines` (`Seq2[Line, error]`), `Stats` |
| `code.go` | Hammasining demosi |
| `iterators_test.go` | break qoidasi, lazy, `iotest.ErrReader`, benchmark |

```bash
cd day-39
go run .
go test -v ./...
go test -bench=. -benchmem
```

---

## 1. Iterator nima?

**Iterator** — qiymatlarni **ketma-ket** beradigan narsa. Slice, map, string, kanal — tayyor iteratorlar.
Go 1.23 gacha **o'z** turingiz (daraxt, bog'langan ro'yxat, fayl qatorlari) ustida `for range` ishlatib bo'lmasdi.

Endi bo'ladi. Iterator — **maxsus shakldagi funksiya**:

```go
// iter paketida:
type Seq[V any]     func(yield func(V) bool)
type Seq2[K, V any] func(yield func(K, V) bool)
```

### Eng oddiy iterator

```go
func Countdown(n int) iter.Seq[int] {
    return func(yield func(int) bool) {
        for i := n; i >= 1; i-- {
            if !yield(i) {
                return
            }
        }
    }
}

for x := range Countdown(3) {
    fmt.Println(x) // 3, 2, 1
}
```

### Go buni qanday bajaradi?

Kompilyator `for x := range Countdown(3) { BODY }` ni taxminan shunday o'giradi:

```go
Countdown(3)(func(x int) bool {
    BODY            // tsikl tanasi
    return true     // davom et (break bo'lsa — return false)
})
```

- **`yield(v)`** — "mana qiymat, tsikl tanasini bajar".
- `yield` **`false`** qaytarsa — tsiklda `break` (yoki `return`) bo'lgan. Iterator **darhol to'xtashi shart**.
- To'xtamasa — **panic**: `range function continued iteration after function for loop body returned false`.

### Push vs Pull

| Tur | Kim boshqaradi | Go'da |
|-----|----------------|-------|
| **Push** | Iterator qiymatlarni o'zi "itaradi" (`yield`) | `iter.Seq` — odatiy |
| **Pull** | Chaqiruvchi o'zi "tortadi" (`next()`) | `iter.Pull(seq)` |

```go
next, stop := iter.Pull(seq)
defer stop()            // SHART — resurslarni bo'shatish
v, ok := next()         // ok=false — tugadi
```
Pull — **ikki iteratorni parallel** yurish kerak bo'lganda (`Zip`), yoki "bittasini ol, keyin o'ylab ko'raman" holatlarida.

---

## 2. Lazy (dangasa) hisoblash

```go
labels := slices.Collect(Take(Map(Filter(Fibonacci(), isEven), toLabel), 6))
```

- `Fibonacci()` — **cheksiz**. Lekin dastur osilib qolmaydi!
- Har bir qiymat zanjir bo'ylab **bittadan** oqib o'tadi: Fibonacci → Filter → Map → Take.
- `Take` 6 ta olgach `return` qiladi → `yield` false → hammasi zanjir bo'ylab to'xtaydi.
- **Oraliq slice yo'q** → xotira tejaladi.

Benchmark (`go test -bench=. -benchmem`):
```
oraliq-slicelar     50931 ns/op   169209 B/op   17 allocs/op
iterator-zanjiri    25545 ns/op        0 B/op    0 allocs/op
```

⚠️ Lekin iterator har doim ham tezroq emas — oddiy holatda oddiy `for` tsikli eng tushunarli va tez. Iteratorni **abstraktsiya** kerak bo'lganda ishlating.

---

## 3. Generic adapterlar

```go
func Filter[V any](seq iter.Seq[V], keep func(V) bool) iter.Seq[V]
func Map[In, Out any](seq iter.Seq[In], f func(In) Out) iter.Seq[Out]
func Take[V any](seq iter.Seq[V], n int) iter.Seq[V]
```

Har biri **iterator oladi → iterator qaytaradi**. Shuning uchun ularni LEGO kabi ulash mumkin.

💡 Standart kutubxonada (hozircha) `Filter`/`Map` **yo'q** — Go jamoasi ularni ataylab qo'shmadi: oddiy `for` tsikli ko'pincha aniqroq. Kerak bo'lsa — o'zingiz yozasiz (10 qator).

---

## 4. Daraxt va rekursiya

```go
func (t *Tree[K]) All() iter.Seq[K] {
    return func(yield func(K) bool) { t.root.walk(yield) }
}

func (n *node[K]) walk(yield func(K) bool) bool {
    if n == nil { return true }
    return n.left.walk(yield) && yield(n.key) && n.right.walk(yield)
}
```

- Rekursiya — daraxt uchun **tabiiy** usul. Iterator bilan uni o'zgartirmasdan ishlatamiz.
- `&&` — **qisqa tutashuv**: chap qism `false` bo'lsa, o'ng qism **bajarilmaydi** → break bo'lganda qolgan tugunlar tekshirilmaydi.
- `nil` pointer'da metod chaqirish mumkin (`n.left.walk` — `n.left` nil bo'lsa ham) — metod ichida tekshiramiz.

### `cmp.Ordered`

```go
type Tree[K cmp.Ordered] struct { ... }
```
`cmp.Ordered` — `<`, `>` operatorlari ishlaydigan **barcha** turlar: butun sonlar, kasr sonlar, `string`.

### Pointerga pointer (`**node`)

```go
p := &t.root               // p — "tugun turadigan JOY"ning manzili
for *p != nil {
    p = &(*p).left         // chap bola JOYIGA o'tamiz
}
*p = &node[K]{key: key}    // bo'sh joyga yozamiz
```
`root` uchun va bolalar uchun alohida `if` yozish shart emas.

---

## 5. Xato qaytaradigan iterator: `Seq2[T, error]`

```go
for line, err := range ReadLines(f) {
    if err != nil { return err }
    process(line)
}
```
- 10 GB faylni ham **xotiraga yuklamasdan**, qatorma-qator.
- Xato — juftlikning ikkinchi qiymati. Bu Go jamoasi tavsiya qilgan odatiy shakl.

---

## 6. `slices` paketi (eng foydalilari)

| Funksiya | Vazifasi |
|----------|----------|
| `slices.Contains(s, v)` | Bormi? |
| `slices.Index(s, v)` / `IndexFunc` | Qayerda? (-1 — yo'q) |
| `slices.Sort(s)` / `SortFunc(s, cmp)` | Tartiblash (joyida) |
| `slices.SortStableFunc` | Barqaror tartiblash (teng elementlar tartibi saqlanadi) |
| `slices.BinarySearch(s, v)` | Tartiblangan slice'da tez qidirish |
| `slices.Min/Max(s)` | Eng kichik/katta (bo'sh slice — panic!) |
| `slices.Equal(a, b)` | Elementma-element tengmi |
| `slices.Clone(s)` | Nusxa |
| `slices.Compact(s)` | Ketma-ket takrorlarni olib tashlash |
| `slices.Reverse(s)` | Teskari (joyida) |
| `slices.DeleteFunc(s, f)` | Shart bo'yicha o'chirish |
| `slices.Insert(s, i, v...)` | i-o'ringa qo'shish |
| **Iteratorlar (1.23+)** | |
| `slices.All(s)` | `Seq2[int, E]` — indeks + element |
| `slices.Values(s)` | `Seq[E]` — faqat elementlar |
| `slices.Backward(s)` | Oxiridan boshiga |
| `slices.Collect(seq)` | Iterator → slice |
| `slices.Sorted(seq)` | Iterator → tartiblangan slice |
| `slices.Chunk(s, n)` | n tadan bo'laklar (batch) |

## 7. `maps` paketi

| Funksiya | Vazifasi |
|----------|----------|
| `maps.Keys(m)` | Kalitlar iteratori (`Seq[K]`) |
| `maps.Values(m)` | Qiymatlar iteratori |
| `maps.All(m)` | `Seq2[K, V]` |
| `maps.Collect(seq2)` | `Seq2` → map |
| `maps.Insert(m, seq2)` | Mavjud map'ga qo'shish |
| `maps.Clone(m)` | Nusxa |
| `maps.Equal(a, b)` | Tengmi |
| `maps.DeleteFunc(m, f)` | Shart bo'yicha o'chirish |

Eng ko'p ishlatiladigan idioma:
```go
keys := slices.Sorted(maps.Keys(m)) // map kalitlarini tartiblangan slice qilib olish — 1 qator!
```

## 8. `cmp` paketi

```go
cmp.Compare(a, b) // a<b → -1, a==b → 0, a>b → +1
cmp.Less(a, b)    // a < b

// Ko'p kalitli tartiblash: birinchi NOL BO'LMAGAN natija
slices.SortFunc(people, func(a, b Person) int {
    return cmp.Or(
        cmp.Compare(b.Age, a.Age),   // 1) yosh bo'yicha kamayish
        cmp.Compare(a.Name, b.Name), // 2) teng bo'lsa — ism bo'yicha
    )
})

port := cmp.Or(os.Getenv("PORT"), "8080") // birinchi bo'sh bo'lmagan qiymat — standart qiymat uchun qulay
```

## 9. Builtin'lar: `min`, `max`, `clear`

```go
min(3, 1, 2)        // 1  — istalgan sondagi argument, istalgan tartiblanadigan tur
max(2.5, 7.1)       // 7.1
min("b", "a")       // "a"

clear(m)            // map: barcha kalitlarni o'chiradi (map nil bo'lmaydi)
clear(s)            // slice: elementlarni NOL qiymatga, uzunlik o'zgarmaydi
```

## 10. Go 1.22 — tsikl o'zgaruvchisi

```go
for i := range 3 {
    go func() { fmt.Println(i) }()
}
```
- **Go 1.21 va oldin:** `i` — **bitta** o'zgaruvchi, hamma goroutine bir xil (oxirgi) qiymatni ko'rishi mumkin edi. `i := i` yozish kerak edi.
- **Go 1.22+:** har aylanishda **yangi** `i`. Xato yo'qoldi. (`go.mod` dagi `go` versiyasi ≥ 1.22 bo'lishi kerak.)

---

## Muhim qoidalar

1. ✅ `yield` false qaytarsa — **darhol** `return`.
2. ✅ `iter.Pull` dan keyin **doim** `defer stop()`.
3. ✅ Iterator nomlari: `All()`, `Values()`, `Keys()`, `Backward()` — standart kutubxona uslubi.
4. ✅ Xato bo'lishi mumkin bo'lsa — `iter.Seq2[T, error]`.
5. ✅ `slices.Sorted(maps.Keys(m))` — tartiblangan kalitlar.
6. ✅ `slices.Sort` joyida o'zgartiradi — asl kerak bo'lsa `slices.Clone`.
7. ❌ Iteratorni hamma joyga tiqishtirmang — oddiy slice va `for` ko'pincha yetarli va aniqroq.
8. ❌ `slices.Min/Max` ni bo'sh slice'da chaqirmang (panic).

## Mashqlar

1. `Chain[V any](seqs ...iter.Seq[V]) iter.Seq[V]` — bir nechta iteratorni ketma-ket ulang.
2. `Tree` ga `Range(from, to K) iter.Seq[K]` qo'shing — faqat oraliqdagi qiymatlar, keraksiz shoxlarga tushmasdan.
3. `Window[V any](seq iter.Seq[V], n int) iter.Seq[[]V]` — "sirpanuvchi oyna": [1 2 3], [2 3 4], ...
4. `ReadLines` ni ishlatib, katta log faylidan faqat `ERROR` qatorlarini sanang.
5. Kun 34 dagi `BookRepository.List` ni `iter.Seq2[domain.Book, error]` qaytaradigan qilib o'zgartiring. Qanday foyda/zarari bor?

## Xulosa

- **Iterator** = `func(yield func(V) bool)`; `for range` bilan ishlaydi; `yield` false — to'xta.
- **Lazy** — faqat kerakli qiymat hisoblanadi; cheksiz ketma-ketliklar ham xavfsiz.
- `slices`, `maps`, `cmp` — kundalik ishlarning 90% i uchun tayyor, generic funksiyalar.
- `min`/`max`/`clear`, `range int`, yangi tsikl semantikasi — kichik, lekin har kuni foydali.

### Keyingi qadam
Kun 40: **Yakuniy loyiha** — URL Shortener servis: 40 kunda o'rganilgan hamma narsa bitta loyihada.
