# Kun 37: Event-Driven — Pub/Sub Event Bus va Background Job Queue

## Kirish

Onlayn do'konda buyurtma yaratildi. Endi kerak:
- mijozga email yuborish,
- PDF chek yaratish,
- analitikani yangilash,
- omborda mahsulotni band qilish.

**Oddiy yondashuv:** buyurtma handler'i hammasini o'zi, ketma-ket chaqiradi.
- ❌ Foydalanuvchi 5 soniya kutadi.
- ❌ Email servisi ishlamasa — buyurtma ham xato beradi.
- ❌ Yangi funksiya (SMS) qo'shish uchun buyurtma kodini o'zgartirish kerak.

**Event-driven yondashuv:**
1. Handler faqat **"OrderCreated" hodisasini e'lon qiladi** (Pub/Sub).
2. Qiziqqan qismlar **obuna** bo'lib, o'z ishini qiladi.
3. Og'ir ishlar **fon navbatiga** (job queue) qo'yiladi, worker'lar bajaradi, xatoda qayta urinadi.

## Fayllar

| Fayl | Nima bor |
|------|----------|
| `eventbus.go` | Generic `Bus[T]`: `Subscribe`, `Publish`, `Close`, sekin obunachini "drop" qilish |
| `jobqueue.go` | `Queue`: worker'lar, retry, panic recover, Dead Letter Queue, graceful shutdown, backpressure |
| `code.go` | Do'kon ssenariysi: hodisa → obunachilar → fon vazifalari → yumshoq to'xtatish |
| `*_test.go` | Mavzu izolyatsiyasi, unsubscribe, drop, DLQ, panic, shutdown timeout, `-race` |

```bash
cd day-37
go run .
go test -v -race ./...
```

---

## 1. Pub/Sub (Publish / Subscribe)

```
                         ┌──► [analitika]   chan, bufer 10
Publish("order.created") ┼──► [bildirishnoma] chan, bufer 10
                         └──► [ombor]       (ertaga qo'shiladi — publisher o'zgarmaydi!)
```

- **Publisher** — kim qabul qilishini **bilmaydi**.
- **Subscriber** — kim yuborganini **bilmaydi**.
- **Topic** (mavzu) — ular orasidagi yagona "kelishuv": `"order.created"`.

Bu **loose coupling** (bo'sh bog'lanish) — qismlarni mustaqil o'zgartirish, qo'shish, olib tashlash mumkin.

### Generic bus

```go
type Bus[T any] struct { ... }
bus := NewBus[OrderCreated]()
bus.Publish("order.created", OrderCreated{OrderID: 1}) // ✅
bus.Publish("order.created", "salom")                  // ❌ kompilyatsiya xatosi
```
`Bus[any]` + type assertion o'rniga generic — xatolar **kompilyatsiya vaqtida** ushlanadi.

### Faqat o'qiladigan kanal: `<-chan T`

```go
func (b *Bus[T]) Subscribe(topic string, buffer int) (<-chan T, func())
```
- `chan T` — o'qish **va** yozish.
- `<-chan T` — faqat **o'qish**. Obunachi kanalga yoza olmaydi va uni **yopa olmaydi** (kompilyator ruxsat bermaydi).
- `chan<- T` — faqat **yozish**.

**Qoida:** kanalni **yaratgan/yozadigan** tomon yopadi, o'quvchi emas.

### Unsubscribe va `sync.Once`

```go
sub.once.Do(func() { close(sub.ch) })
```
Kanalni **ikki marta** yopish — **panic**. `Unsubscribe` ham, `Close` ham kanalni yopishi mumkin. `sync.Once` funksiyani **faqat bir marta** bajaradi — necha marta chaqirilmasin.

### Sekin obunachi muammosi

Obunachi xabarni o'qishga ulgurmayapti, buferi to'ldi. Variantlar:

| Strategiya | Plyus | Minus |
|------------|-------|-------|
| **Block** (kutish) | Xabar yo'qolmaydi | Bitta sekin obunachi **hamma**ni to'xtatadi |
| **Drop** (tashlash) ✅ | Tizim ishlayveradi | Xabar yo'qoladi (`Dropped()` bilan sanaymiz) |
| Timeout bilan kutish | O'rtacha | Murakkabroq |

```go
select {
case sub.ch <- msg: delivered++
default:           b.dropped.Add(1) // kutmaymiz
}
```
`select` + `default` = **bloklanmaydigan** (non-blocking) yuborish.

### Yopilgan kanalga yozish — panic!

Publish kanalga yozayotganda boshqa goroutine Unsubscribe qilib kanalni yopsa — **panic: send on closed channel**.
Yechim: `Publish` — `RLock`, `Unsubscribe`/`Close` — `Lock`. Yopish faqat hech kim yozmayotganda bo'ladi.
Publish **bloklanmaydi** (default), shuning uchun RLock'ni uzoq ushlab turmaydi.

### In-memory bus cheklovlari
- Dastur to'xtasa — xabarlar **yo'qoladi**.
- Faqat **bitta jarayon** ichida ishlaydi.
- Ko'p servisli tizimlarda **message broker**: NATS, Kafka, RabbitMQ, Redis Streams, Google Pub/Sub.

---

## 2. Background Job Queue

```
Enqueue ──► [ chan Job (bufer 100) ] ──┬──► worker 1
                                       ├──► worker 2  ──► ✅ bajarildi
                                       └──► worker 3       🔁 qayta urinish
                                                           ☠️  DLQ
```

### Worker'lar

```go
for i := range q.cfg.Workers {
    q.wg.Go(func() { q.worker(ctx, i+1) })
}

func (q *Queue) worker(ctx context.Context, id int) {
    for job := range q.jobs { // kanal yopilib, BO'SHAGUNCHA
        q.process(ctx, job)
    }
}
```
- Bitta kanal, ko'p o'quvchi — Go har bir vazifani **faqat bitta** worker'ga beradi.
- `for range` kanal **yopilib bo'shagandan** keyin tugaydi — shu graceful shutdown asosi.

### Retry va Dead Letter Queue (DLQ)

```go
for attempt := 1; attempt <= MaxAttempts; attempt++ {
    if err = q.safeRun(ctx, h, job); err == nil { return }
    // kutish: Backoff × attempt
}
q.toDLQ(job, err, MaxAttempts)
```
**DLQ** — "o'lik xatlar qutisi": hech qanday urinish bilan bajarilmagan vazifalar. Ularni:
- loglash/alert berish,
- qo'lda tekshirish,
- xato tuzatilgach qayta navbatga qo'yish mumkin.

DLQ bo'lmasa — xato vazifalar **jimgina yo'qoladi** yoki **abadiy** qayta urinadi.

### Panic → xato (`recover`)

```go
func (q *Queue) safeRun(ctx context.Context, h HandlerFunc, job Job) (err error) {
    defer func() {
        if r := recover(); r != nil {
            err = fmt.Errorf("panic: %v", r)
        }
    }()
    return h(ctx, job)
}
```
- Goroutine ichida **recover qilinmagan panic BUTUN dasturni** yiqitadi.
- `recover()` faqat **`defer` ichida** ishlaydi.
- **Nomlangan qaytariladigan qiymat** `(err error)` — defer uni `return` dan **keyin** ham o'zgartira oladi.
- ⚠️ `recover` — xatolarni boshqarishning odatiy usuli **emas**. Faqat "chegara"larda: HTTP server (net/http o'zi qiladi), worker, plugin.

### Backpressure (teskari bosim)

```go
select {
case q.jobs <- job:  return job.ID, nil
case <-ctx.Done():   return "", ctx.Err()
}
```
Navbat to'la → `Enqueue` **kutadi**. Bu ishlab chiqaruvchini sekinlashtiradi va xotira cheksiz o'smaydi.
Cheksiz navbat (`[]Job` + append) — yuk ko'payganda **xotira tugashi** bilan yakunlanadi.

### Ikki xil to'xtatish

| Usul | Nima bo'ladi | Qachon |
|------|--------------|--------|
| `Shutdown(ctx)` — **yumshoq** | Yangi vazifa qabul qilinmaydi; navbatdagilar va joriylar **oxirigacha** bajariladi | Deploy, SIGTERM |
| Worker `ctx` ni `cancel()` — **keskin** | Joriy vazifalar bekor qilinadi, retry to'xtaydi, DLQ ga | Shutdown timeout tugasa |

```go
func (q *Queue) Shutdown(ctx context.Context) error {
    q.mu.Lock(); q.closed = true; close(q.jobs); q.mu.Unlock()
    done := make(chan struct{})
    go func() { q.wg.Wait(); close(done) }()
    select {
    case <-done:       return nil
    case <-ctx.Done(): return ctx.Err()
    }
}
```
`wg.Wait()` ni timeout bilan kutish uchun — uni goroutine'ga o'rab, `done` kanali orqali `select` qilamiz.

### To'xtatish TARTIBI (code.go)

```
1. bus.Close()        → obunachilar for-range'dan chiqadi
2. subsWG.Wait()      → obunachilar oxirgi vazifalarni navbatga qo'yib bo'ladi
3. queue.Shutdown()   → navbat bo'shaguncha bajariladi
```
Tartib teskari bo'lsa — obunachi yopilgan navbatga qo'shmoqchi bo'ladi → `ErrQueueClosed` → vazifa **yo'qoladi**.

### In-memory navbat cheklovlari
- Dastur yiqilsa — navbatdagi vazifalar **yo'qoladi**.
- Production'da: bazaga asoslangan navbat (PostgreSQL + `SELECT ... FOR UPDATE SKIP LOCKED`), Redis (asynq), RabbitMQ, SQS.
- "**At-least-once**" — vazifa kamida bir marta bajariladi, lekin **ikki marta** ham bajarilishi mumkin → handler'lar **idempotent** bo'lishi kerak (Kun 36).

---

## 3. Pub/Sub vs Job Queue

| | Pub/Sub | Job Queue |
|--|---------|-----------|
| Bitta xabarni nechta oluvchi | **Hamma** obunachilar | **Bitta** worker |
| Maqsad | "Nimadir bo'ldi" deb xabar berish | "Buni bajar" deb topshirish |
| Nom | Hodisa — o'tgan zamon: `OrderCreated` | Buyruq — buyruq mayli: `SendEmail` |
| Yo'qolish | Drop mumkin | Retry + DLQ |

---

## Muhim qoidalar

1. ✅ Kanalni **yozuvchi** yopadi; `sync.Once` bilan bir marta.
2. ✅ Obunachilarga `<-chan T` qaytaring.
3. ✅ Sekin iste'molchi siyosatini **ongli** tanlang (drop/block) va **o'lchang**.
4. ✅ Navbat **chegaralangan** (bounded) bo'lsin — backpressure.
5. ✅ Worker'da `recover` — bitta vazifa butun dasturni yiqitmasin.
6. ✅ Retry + DLQ; handler'lar idempotent.
7. ✅ Graceful shutdown: avval kirishni yop, keyin bo'shat, timeout bilan.
8. ❌ Hodisa handler'ida og'ir ish qilmang — navbatga qo'ying.

## Mashqlar

1. Bus'ga wildcard qo'shing: `"order.*"` obunachisi `"order.created"` va `"order.paid"` ni oladi.
2. Job'ga `RunAt time.Time` qo'shing — kechiktirilgan vazifalar (masalan "24 soatdan keyin eslatma").
3. DLQ dagi vazifalarni qayta navbatga qo'yadigan `RetryDead()` metodini yozing.
4. Kun 36 dagi eksponensial backoff + jitter'ni `process` ga ulang.
5. Vazifa turlari bo'yicha alohida limit: "send_email" uchun ko'pi bilan 2 ta parallel worker (semaphore — buferli kanal).

## Xulosa

- **Pub/Sub** — "nimadir bo'ldi" xabarini ko'p qiziqqanlarga; publisher va subscriber bir-birini bilmaydi.
- **Job Queue** — og'ir ishni fonga; worker'lar, retry, DLQ, backpressure.
- **Graceful shutdown** — kirishni yopish → bo'shatish → timeout.
- In-memory versiyalar o'rganish uchun; production'da broker/bazaga asoslangan navbat.

### Keyingi qadam
Kun 38: **Templates va embed** — `html/template` bilan xavfsiz HTML, `text/template`, `embed.FS` bilan fayllarni binarga joylash.
