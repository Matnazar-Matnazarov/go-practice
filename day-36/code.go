// Kun 36: Resilience Patterns — Retry, Exponential Backoff, Jitter, Timeout, Circuit Breaker.
// "Resilience" — chidamlilik: tizim qismlari ishdan chiqqanda ham butun tizim yiqilmasligi.
// Ishga tushirish: go run .        Testlar: go test -v ./...
package main

import (
	"context"           // timeout va bekor qilish
	"errors"            // errors.Is, errors.As
	"fmt"               // chiqarish
	"net/http"          // HTTP server/client
	"net/http/httptest" // vaqtinchalik test server
	"sync/atomic"       // atomic.Int32 — goroutine'lar orasida xavfsiz hisoblagich
	"time"              // vaqt
)

func main() {
	demoBackoff()
	demoRetry()
	demoPermanent()
	demoTimeout()
	demoCircuitBreaker()
	demoHTTP()
}

// demoBackoff — kutish vaqtlari qanday o'sishini ko'rsatadi.
func demoBackoff() {
	fmt.Println("=== 1. Exponential backoff ===")
	p := DefaultRetryPolicy()
	p.Jitter = false // aniq qiymatlarni ko'rish uchun jitter'siz
	for n := 1; n <= 6; n++ {
		withJitter := p          // struct nusxasi
		withJitter.Jitter = true // nusxada jitter yoqamiz
		fmt.Printf("  %d-xatodan keyin: %-8v (jitter bilan: %v)\n", n, p.Backoff(n), withJitter.Backoff(n).Round(time.Millisecond))
	}
}

// demoRetry — 3 marta xato beradigan "beqaror" operatsiya.
func demoRetry() {
	fmt.Println("\n=== 2. Retry: 3 marta xato, 4-chisida muvaffaqiyat ===")
	calls := 0 // nechta chaqiruv bo'lgani (closure ichida o'zgaradi)
	op := func(ctx context.Context) error {
		calls++
		if calls <= 3 {
			return fmt.Errorf("vaqtinchalik xato #%d", calls)
		}
		return nil
	}

	p := RetryPolicy{MaxAttempts: 5, BaseDelay: 50 * time.Millisecond, MaxDelay: time.Second, Multiplier: 2}
	p.OnRetry = func(attempt int, err error, delay time.Duration) { // har qayta urinishda log
		fmt.Printf("  urinish %d: %v → %v kutamiz\n", attempt, err, delay)
	}

	start := time.Now()
	err := Retry(context.Background(), p, op)
	fmt.Printf("  natija: %v, chaqiruvlar: %d, vaqt: ~%v\n", err, calls, time.Since(start).Round(10*time.Millisecond))
}

// demoPermanent — doimiy xato retry'ni darhol to'xtatadi.
func demoPermanent() {
	fmt.Println("\n=== 3. Permanent xato — qayta urinilmaydi ===")
	calls := 0
	errNotFound := errors.New("foydalanuvchi topilmadi")
	err := Retry(context.Background(), DefaultRetryPolicy(), func(ctx context.Context) error {
		calls++
		return Permanent(errNotFound) // 404 — necha marta so'rasak ham topilmaydi
	})
	fmt.Printf("  xato: %v, chaqiruvlar: %d, errors.Is: %v\n", err, calls, errors.Is(err, errNotFound))
}

// demoTimeout — umumiy vaqt chegarasi: retry abadiy davom etmaydi.
func demoTimeout() {
	fmt.Println("\n=== 4. Context timeout — retry umumiy vaqt bilan cheklangan ===")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond) // jami 300ms
	defer cancel()

	p := RetryPolicy{MaxAttempts: 100, BaseDelay: 100 * time.Millisecond, MaxDelay: time.Second, Multiplier: 2}
	err := Retry(ctx, p, func(ctx context.Context) error { return errors.New("server javob bermayapti") })
	fmt.Printf("  xato: %v\n  DeadlineExceeded mi? %v\n", err, errors.Is(err, context.DeadlineExceeded))
}

// demoCircuitBreaker — holatlar o'zgarishini ko'rsatadi.
func demoCircuitBreaker() {
	fmt.Println("\n=== 5. Circuit Breaker ===")
	cb := NewCircuitBreaker(3, 200*time.Millisecond) // 3 xato → OPEN, 200ms dan keyin HALF-OPEN
	cb.OnStateChange(func(from, to State) {
		fmt.Printf("  ⚡ holat: %s → %s\n", from, to) // State.String() avtomatik chaqiriladi
	})

	healthy := false // tashqi servis holati (simulyatsiya)
	callService := func() error {
		if !healthy {
			return errors.New("servis ishlamayapti")
		}
		return nil
	}

	for i := 1; i <= 5; i++ { // 5 so'rov: 3 tasi xato, keyin breaker ochiladi va 2 tasi DARHOL rad etiladi
		err := cb.Execute(callService)
		fmt.Printf("  so'rov %d: %v\n", i, err)
	}

	fmt.Println("  ... 250ms kutamiz, servis tiklandi ...")
	time.Sleep(250 * time.Millisecond)
	healthy = true

	err := cb.Execute(callService) // HALF-OPEN: sinov so'rovi
	fmt.Printf("  sinov so'rovi: %v, holat: %s\n", err, cb.State())
}

// demoHTTP — haqiqiy HTTP: server 2 marta 503 qaytaradi, keyin 200.
func demoHTTP() {
	fmt.Println("\n=== 6. HTTP + Retry ===")
	var hits atomic.Int32 // server handler'lari har xil goroutine'larda — oddiy int xavfli
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) <= 2 { // Add — qo'shib, YANGI qiymatni qaytaradi
			http.Error(w, "band", http.StatusServiceUnavailable) // 503
			return
		}
		fmt.Fprint(w, "salom, nihoyat!")
	}))
	defer srv.Close()

	client := &http.Client{Timeout: 2 * time.Second} // HAR DOIM client timeout'ini qo'ying!
	p := RetryPolicy{MaxAttempts: 4, BaseDelay: 50 * time.Millisecond, MaxDelay: time.Second, Multiplier: 2, Jitter: true}
	p.OnRetry = func(attempt int, err error, delay time.Duration) {
		fmt.Printf("  urinish %d: %v → %v\n", attempt, err, delay.Round(time.Millisecond))
	}

	body, err := FetchWithRetry(context.Background(), client, srv.URL, p)
	fmt.Printf("  javob: %q, xato: %v, server so'rovlar: %d\n", body, err, hits.Load())

	// 404 — doimiy xato: bitta so'rovdan keyin to'xtaydi.
	notFound := httptest.NewServer(http.NotFoundHandler()) // doim 404 qaytaradigan tayyor handler
	defer notFound.Close()
	_, err = FetchWithRetry(context.Background(), client, notFound.URL, p)
	var statusErr *HTTPStatusError
	if errors.As(err, &statusErr) {
		fmt.Printf("  404 server: %v (status=%d, qayta urinilmadi)\n", err, statusErr.Code)
	}
}
