// Bu fayl BACKGROUND JOB QUEUE (fon vazifalari navbati) ni ko'rsatadi.
//
// Muammo: foydalanuvchi buyurtma berdi. Email yuborish 2 soniya, PDF chek yaratish 3 soniya.
// Agar HTTP handler bularni o'zi bajarsa — foydalanuvchi 5 soniya kutadi. Email servisi ishlamasa — buyurtma ham xato!
//
// Yechim: handler faqat "vazifa"ni (job) navbatga qo'yadi va DARHOL javob qaytaradi.
// Fon'dagi worker'lar (ishchilar) navbatdan vazifalarni olib, bajaradi. Xato bo'lsa — qayta urinadi.
// Bir necha urinishdan keyin ham bo'lmasa — "Dead Letter Queue" (DLQ, "o'lik xatlar qutisi")ga tushadi.
//
//	Enqueue ──► [ chan Job (bufer) ] ──► worker 1 ──┐
//	                                 ├──► worker 2 ──┼─► muvaffaqiyat ✅
//	                                 └──► worker 3 ──┘   yoki retry 🔁 yoki DLQ ☠️
package main

import (
	"context"     // bekor qilish
	"errors"      // sentinel xatolar
	"fmt"         // fmt.Errorf, fmt.Sprintf
	"log/slog"    // log
	"sync"        // WaitGroup, Mutex, RWMutex
	"sync/atomic" // hisoblagichlar
	"time"        // backoff
)

// ErrQueueClosed — navbat yopilgandan keyin Enqueue chaqirildi.
var ErrQueueClosed = errors.New("navbat yopilgan")

// Job — bitta fon vazifasi.
type Job struct {
	ID      string // ID — noyob identifikator (log va kuzatish uchun)
	Type    string // Type — vazifa turi: "send_email", "generate_pdf"... qaysi handler bajarishini belgilaydi
	Payload string // Payload — vazifa ma'lumotlari (real tizimda odatda JSON)
}

// HandlerFunc — vazifani bajaradigan funksiya turi. Xato qaytarsa — qayta urinish.
type HandlerFunc func(ctx context.Context, job Job) error

// FailedJob — DLQ dagi yozuv: qaysi vazifa, nima uchun, necha urinishdan keyin.
type FailedJob struct {
	Job      Job
	Err      error
	Attempts int
}

// QueueConfig — sozlamalar.
type QueueConfig struct {
	Workers     int           // Workers — parallel ishchilar soni
	Buffer      int           // Buffer — navbat sig'imi (to'lsa Enqueue kutadi — "backpressure")
	MaxAttempts int           // MaxAttempts — bitta vazifaga jami urinishlar
	Backoff     time.Duration // Backoff — urinishlar orasidagi asosiy kutish (urinish raqamiga ko'paytiriladi)
}

// Queue — fon vazifalari navbati.
type Queue struct {
	cfg      QueueConfig
	jobs     chan Job               // jobs — navbatning o'zi (buferli kanal)
	handlers map[string]HandlerFunc // handlers — vazifa turi => bajaruvchi
	logger   *slog.Logger

	mu     sync.RWMutex // mu — closed va kanalga yozishni himoyalaydi
	closed bool

	wg sync.WaitGroup // wg — worker'lar tugashini kutish uchun

	dlqMu sync.Mutex  // dlqMu — dlq slice'ini himoyalaydi
	dlq   []FailedJob // dlq — muvaffaqiyatsiz vazifalar

	seq       atomic.Int64 // seq — avtomatik ID uchun hisoblagich
	processed atomic.Int64 // processed — muvaffaqiyatli bajarilganlar
	retries   atomic.Int64 // retries — jami qayta urinishlar
}

// NewQueue — navbat yaratadi (hali ishga tushirilmagan).
func NewQueue(cfg QueueConfig, logger *slog.Logger) *Queue {
	if cfg.Workers < 1 { // noto'g'ri qiymatlardan himoya
		cfg.Workers = 1
	}
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = 1
	}
	return &Queue{
		cfg:      cfg,
		jobs:     make(chan Job, cfg.Buffer),
		handlers: make(map[string]HandlerFunc),
		logger:   logger,
	}
}

// Register — vazifa turi uchun handler. Start'dan OLDIN chaqirilishi kerak (keyin map faqat o'qiladi — qulf shart emas).
func (q *Queue) Register(jobType string, h HandlerFunc) {
	q.handlers[jobType] = h
}

// Start — worker'larni ishga tushiradi.
// ctx — worker'larning "hayot" context'i: bekor qilinsa, bajarilayotgan vazifalar ham bekor qilinadi (keskin to'xtash).
// Yumshoq to'xtatish uchun Shutdown ishlating.
func (q *Queue) Start(ctx context.Context) {
	for i := range q.cfg.Workers {
		q.wg.Go(func() { q.worker(ctx, i+1) }) // har bir worker — alohida goroutine
	}
}

// Enqueue — vazifani navbatga qo'yadi. ID bo'sh bo'lsa — avtomatik beriladi.
// Navbat to'la bo'lsa — joy bo'shaguncha KUTADI (yoki ctx bekor bo'lguncha). Bu "backpressure" — ortiqcha yukdan himoya.
func (q *Queue) Enqueue(ctx context.Context, job Job) (string, error) {
	q.mu.RLock() // RLock: ko'p goroutine bir vaqtda qo'sha oladi; Shutdown (Lock) esa kutadi
	defer q.mu.RUnlock()

	if q.closed {
		return "", ErrQueueClosed
	}
	if job.ID == "" {
		job.ID = fmt.Sprintf("job-%d", q.seq.Add(1)) // job-1, job-2, ...
	}

	select {
	case q.jobs <- job: // navbatga qo'yildi
		return job.ID, nil
	case <-ctx.Done(): // chaqiruvchi kutishdan voz kechdi
		return "", ctx.Err()
	}
}

// worker — navbatdan vazifalarni olib bajaradi. Kanal yopilib, bo'shaganda tugaydi.
func (q *Queue) worker(ctx context.Context, id int) {
	q.logger.Debug("worker ishga tushdi", "worker", id)
	// for job := range kanal — kanal YOPILGUNCHA va undagi barcha qiymatlar olinguncha aylanadi.
	for job := range q.jobs {
		q.process(ctx, job)
	}
	q.logger.Debug("worker to'xtadi", "worker", id)
}

// process — bitta vazifani retry bilan bajaradi.
func (q *Queue) process(ctx context.Context, job Job) {
	h, ok := q.handlers[job.Type]
	if !ok { // noma'lum tur — qayta urinish befoyda
		q.toDLQ(job, fmt.Errorf("%q turi uchun handler yo'q", job.Type), 0)
		return
	}

	var err error
	for attempt := 1; attempt <= q.cfg.MaxAttempts; attempt++ {
		err = q.safeRun(ctx, h, job)
		if err == nil {
			q.processed.Add(1)
			q.logger.Info("vazifa bajarildi", "id", job.ID, "type", job.Type, "attempt", attempt)
			return
		}
		if attempt == q.cfg.MaxAttempts { // oxirgi urinish — kutmaymiz
			break
		}

		q.retries.Add(1)
		delay := q.cfg.Backoff * time.Duration(attempt) // chiziqli backoff: 1x, 2x, 3x (Kun 36 da eksponensial)
		q.logger.Warn("vazifa xato, qayta urinamiz", "id", job.ID, "attempt", attempt, "err", err, "delay", delay)

		select {
		case <-time.After(delay): // time.After — delay dan keyin qiymat yuboradigan kanal
		case <-ctx.Done(): // keskin to'xtatish — qayta urinmaymiz
			q.toDLQ(job, ctx.Err(), attempt)
			return
		}
	}
	q.toDLQ(job, err, q.cfg.MaxAttempts)
}

// safeRun — handler'ni chaqiradi va PANIC ni oddiy xatoga aylantiradi.
// Bitta buzuq vazifa (masalan nil pointer) BUTUN dasturni yiqitmasligi kerak.
func (q *Queue) safeRun(ctx context.Context, h HandlerFunc, job Job) (err error) { // err — nomlangan qaytariladigan qiymat
	defer func() {
		// recover() — faqat defer ichida ishlaydi. Panic bo'lgan bo'lsa — uning qiymatini qaytaradi va panic'ni TO'XTATADI.
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r) // nomlangan err ni o'zgartiramiz — funksiya shu xatoni qaytaradi
		}
	}()
	return h(ctx, job)
}

// toDLQ — vazifani "o'lik xatlar" ro'yxatiga qo'shadi.
func (q *Queue) toDLQ(job Job, err error, attempts int) {
	q.dlqMu.Lock()
	defer q.dlqMu.Unlock()
	q.dlq = append(q.dlq, FailedJob{Job: job, Err: err, Attempts: attempts})
	q.logger.Error("vazifa DLQ ga tushdi", "id", job.ID, "type", job.Type, "attempts", attempts, "err", err)
}

// DeadLetters — DLQ nusxasi. Nusxa — chaqiruvchi o'zgartirsa ham ichki holat buzilmaydi.
func (q *Queue) DeadLetters() []FailedJob {
	q.dlqMu.Lock()
	defer q.dlqMu.Unlock()
	out := make([]FailedJob, len(q.dlq))
	copy(out, q.dlq) // copy — builtin: elementlarni bir slice'dan boshqasiga ko'chiradi
	return out
}

// Stats — oddiy statistika.
func (q *Queue) Stats() (processed, retries int64, dead int) {
	q.dlqMu.Lock()
	dead = len(q.dlq)
	q.dlqMu.Unlock()
	return q.processed.Load(), q.retries.Load(), dead
}

// Shutdown — YUMSHOQ to'xtatish (graceful shutdown):
//  1. yangi vazifalar qabul qilinmaydi (ErrQueueClosed);
//  2. navbatda qolganlari va bajarilayotganlari OXIRIGACHA bajariladi;
//  3. ctx muddati tugasa — kutishni to'xtatib, xato qaytaradi.
func (q *Queue) Shutdown(ctx context.Context) error {
	q.mu.Lock() // Enqueue'lar (RLock) tugashini kutadi — yopilgan kanalga yozish bo'lmaydi
	if !q.closed {
		q.closed = true
		close(q.jobs) // worker'larning "for range" tsikli navbat bo'shagach tugaydi
	}
	q.mu.Unlock()

	done := make(chan struct{}) // struct{} — 0 baytli "signal" turi
	go func() {
		q.wg.Wait() // barcha worker'lar tugashini kutamiz
		close(done) // signal beramiz
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("shutdown tugamadi: %w", ctx.Err())
	}
}
