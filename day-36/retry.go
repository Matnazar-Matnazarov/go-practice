// Bu fayl RETRY (qayta urinish) va EXPONENTIAL BACKOFF (eksponensial kutish) pattern'ini ko'rsatadi.
//
// Muammo: tarmoq ishonchsiz. Tashqi API ba'zan 503 qaytaradi, ulanish uziladi, baza bir lahzaga band bo'ladi.
// Bunday "vaqtinchalik" (transient) xatolarda bir oz kutib QAYTA urinish ko'pincha muvaffaqiyatli bo'ladi.
//
// Lekin oddiy "darhol qayta urin" — xavfli: allaqachon qiynalayotgan serverga yanada ko'p so'rov ketadi.
// Shuning uchun har urinishdan keyin kutish vaqti OSHIB boradi: 100ms, 200ms, 400ms, 800ms...
package main

import (
	"context"      // context.Context — bekor qilish va timeout
	"errors"       // errors.As, errors.New
	"fmt"          // fmt.Errorf
	"math"         // math.Pow — darajaga ko'tarish
	"math/rand/v2" // rand.N — tasodifiy son (jitter uchun). v2 — Go 1.22+ dagi yangi, qulayroq API
	"time"         // time.Duration, time.NewTimer
)

// ErrRetriesExhausted — barcha urinishlar tugadi, lekin muvaffaqiyat bo'lmadi.
var ErrRetriesExhausted = errors.New("urinishlar tugadi")

// RetryPolicy — qayta urinish qoidalari. Struct'da saqlash — sozlamalarni bir joyda jamlaydi.
type RetryPolicy struct {
	MaxAttempts int           // MaxAttempts — JAMI urinishlar soni (1 = qayta urinish yo'q)
	BaseDelay   time.Duration // BaseDelay — birinchi kutish (masalan 100ms)
	MaxDelay    time.Duration // MaxDelay — kutishning yuqori chegarasi (cheksiz o'smasligi uchun)
	Multiplier  float64       // Multiplier — har safar necha baravar oshadi (odatda 2)
	Jitter      bool          // Jitter — kutishga tasodifiylik qo'shish (pastda tushuntirilgan)

	// OnRetry — har qayta urinishdan OLDIN chaqiriladigan ixtiyoriy funksiya (log yozish uchun).
	// nil bo'lishi mumkin — shuning uchun chaqirishdan oldin tekshiramiz.
	OnRetry func(attempt int, err error, delay time.Duration)
}

// DefaultRetryPolicy — ko'p holatlar uchun yaxshi boshlang'ich qiymatlar.
func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		MaxAttempts: 5,                      // 1 ta asosiy + 4 ta qayta urinish
		BaseDelay:   100 * time.Millisecond, // 100ms dan boshlaymiz
		MaxDelay:    2 * time.Second,        // 2 soniyadan oshmaydi
		Multiplier:  2,                      // har safar 2 barobar
		Jitter:      true,                   // tasodifiylik yoqilgan
	}
}

// Backoff — n-chi muvaffaqiyatsiz urinishdan keyin qancha kutish kerak (n = 1, 2, 3, ...).
//
// Formula: BaseDelay * Multiplier^(n-1), lekin MaxDelay dan oshmaydi.
//
//	n=1 → 100ms, n=2 → 200ms, n=3 → 400ms, n=4 → 800ms, n=5 → 1.6s, n=6 → 2s (chegara)
//
// JITTER nima uchun kerak? Tasavvur qiling: server 1 soniyaga o'chdi va 10 000 ta mijoz bir vaqtda xato oldi.
// Jitter bo'lmasa — hammasi AYNAN 100ms dan keyin, keyin AYNAN 200ms dan keyin... yana bir vaqtda urinadi
// ("thundering herd" — podaning bir vaqtda yugurishi). Jitter so'rovlarni vaqt bo'yicha "sochib" yuboradi.
func (p RetryPolicy) Backoff(n int) time.Duration {
	// time.Duration — aslida int64 (nanosoniyalar). Ko'paytirish uchun float64 ga o'tkazamiz.
	d := float64(p.BaseDelay) * math.Pow(p.Multiplier, float64(n-1)) // math.Pow(2, 3) = 8
	if d > float64(p.MaxDelay) {                                     // yuqori chegara
		d = float64(p.MaxDelay)
	}
	delay := time.Duration(d) // float64 => time.Duration

	if p.Jitter && delay > 0 {
		// "Full jitter": [0, delay] oralig'idagi tasodifiy qiymat.
		// rand.N(n) — [0, n) oralig'ida tasodifiy son. Generic: time.Duration bilan ham ishlaydi.
		delay = rand.N(delay + 1)
	}
	return delay
}

// permanentError — "bu xatoni qayta urinish BEFOYDA" degan belgi.
// Masalan: 404 Not Found, 401 Unauthorized, validatsiya xatosi — necha marta urinsak ham natija o'zgarmaydi.
type permanentError struct{ err error }

// Error — error interfeysi.
func (e *permanentError) Error() string { return e.err.Error() }

// Unwrap — errors.Is/As ichkaridagi asl xatoga "yetib borishi" uchun.
func (e *permanentError) Unwrap() error { return e.err }

// Permanent — xatoni "doimiy" deb belgilaydi. Retry uni ko'rsa darhol to'xtaydi.
func Permanent(err error) error {
	if err == nil { // nil ni o'rab qo'ysak — nil bo'lmagan xato paydo bo'lib qoladi! Ehtiyot bo'lish kerak.
		return nil
	}
	return &permanentError{err: err}
}

// Retry — op ni muvaffaqiyatli bo'lguncha (yoki urinishlar tugaguncha, yoki ctx bekor bo'lguncha) chaqiradi.
//
// op ham ctx oladi: har bir urinish ichida ham bekor qilishni hurmat qilishi uchun.
func Retry(ctx context.Context, p RetryPolicy, op func(ctx context.Context) error) error {
	if p.MaxAttempts < 1 { // noto'g'ri sozlamadan himoya — kamida 1 marta urinamiz
		p.MaxAttempts = 1 // p — nusxa (qiymat bo'yicha kelgan), chaqiruvchining struct'i o'zgarmaydi
	}

	var lastErr error // lastErr — oxirgi urinish xatosi (oxirida qaytarish uchun)

	for attempt := 1; attempt <= p.MaxAttempts; attempt++ {
		// Urinishdan oldin: balki allaqachon bekor qilingandir?
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("retry bekor qilindi: %w", err)
		}

		lastErr = op(ctx) // ASOSIY ISH
		if lastErr == nil {
			return nil // muvaffaqiyat — darhol chiqamiz
		}

		// Doimiy xatomi? Unda qayta urinish befoyda.
		var perm *permanentError
		if errors.As(lastErr, &perm) {
			return perm.err // o'ramni olib, asl xatoni qaytaramiz
		}

		if attempt == p.MaxAttempts { // oxirgi urinish edi — kutish shart emas
			break
		}

		delay := p.Backoff(attempt) // qancha kutish kerak
		if p.OnRetry != nil {
			p.OnRetry(attempt, lastErr, delay) // log uchun xabar beramiz
		}

		// time.Sleep(delay) EMAS! Sleep paytida ctx bekor qilinsa ham, uxlab yotaverar edik.
		// Timer + select: ikkalasidan qaysi biri birinchi bo'lsa — o'sha ishlaydi.
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done(): // bekor qilindi yoki timeout
			timer.Stop() // taymerni to'xtatamiz (resurs bo'shatiladi)
			return fmt.Errorf("retry bekor qilindi (%d urinishdan keyin): %w", attempt, ctx.Err())
		case <-timer.C: // kutish tugadi — keyingi urinishga
		}
	}

	// Ikkita %w (Go 1.20+): natija xato HAM ErrRetriesExhausted, HAM lastErr ga errors.Is bilan mos keladi.
	return fmt.Errorf("%w (%d urinish): %w", ErrRetriesExhausted, p.MaxAttempts, lastErr)
}
