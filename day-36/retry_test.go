// Bu testlarda testing/synctest (Go 1.25+) ishlatiladi.
//
// Muammo: retry 100ms, 200ms, 400ms... kutadi. Haqiqiy vaqt bilan test sekin va beqaror bo'ladi.
// Yechim: synctest.Test(t, func(t){...}) ichida "pufak" (bubble) yaratiladi:
//   - pufak ichida SOXTA soat ishlaydi (boshlanishi: 2000-01-01 00:00 UTC);
//   - barcha goroutine'lar bloklanganda (Sleep, Timer, kanal kutish) soat DARHOL oldinga suriladi;
//   - natija: 10 soniyalik kutish testda ~0 ms davom etadi va vaqt ANIQ o'lchanadi.
package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest" // soxta vaqtli "pufak"
	"time"
)

// noJitter — testlarda aniq kutish qiymatlari uchun.
func noJitter(attempts int) RetryPolicy {
	return RetryPolicy{MaxAttempts: attempts, BaseDelay: 100 * time.Millisecond, MaxDelay: time.Second, Multiplier: 2}
}

func TestBackoff_Exponential(t *testing.T) {
	p := noJitter(10)
	want := []time.Duration{100, 200, 400, 800, 1000, 1000} // millisekundlarda; 5-dan boshlab MaxDelay (1s)
	for i, w := range want {
		if got := p.Backoff(i + 1); got != w*time.Millisecond {
			t.Errorf("Backoff(%d) = %v, want %v", i+1, got, w*time.Millisecond)
		}
	}
}

// TestBackoff_JitterBounds — jitter bilan qiymat doim [0, delay] oralig'ida.
func TestBackoff_JitterBounds(t *testing.T) {
	p := noJitter(10)
	p.Jitter = true
	for range 1000 { // 1000 marta tekshiramiz — tasodifiylikni "ushlash" uchun
		if d := p.Backoff(3); d < 0 || d > 400*time.Millisecond {
			t.Fatalf("jitter chegaradan chiqdi: %v", d)
		}
	}
}

// TestRetry_SucceedsAfterFailures — 2 xato, 3-chi muvaffaqiyat. Kutish: 100ms + 200ms = 300ms (soxta vaqtda aniq).
func TestRetry_SucceedsAfterFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		start := time.Now() // pufak ichida — soxta vaqt

		err := Retry(t.Context(), noJitter(5), func(ctx context.Context) error {
			calls++
			if calls < 3 {
				return errors.New("vaqtinchalik")
			}
			return nil
		})

		if err != nil {
			t.Fatalf("xato kutilmagan edi: %v", err)
		}
		if calls != 3 {
			t.Errorf("calls = %d, want 3", calls)
		}
		if elapsed := time.Since(start); elapsed != 300*time.Millisecond { // soxta vaqt — ANIQ tenglik!
			t.Errorf("kutish = %v, want 300ms", elapsed)
		}
	})
}

// TestRetry_Exhausted — hamma urinish muvaffaqiyatsiz: ikkala xato ham errors.Is bilan topiladi.
func TestRetry_Exhausted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errBoom := errors.New("boom")
		calls := 0
		err := Retry(t.Context(), noJitter(4), func(ctx context.Context) error {
			calls++
			return errBoom
		})

		if calls != 4 {
			t.Errorf("calls = %d, want 4", calls)
		}
		if !errors.Is(err, ErrRetriesExhausted) || !errors.Is(err, errBoom) { // ikki %w ishlayaptimi?
			t.Errorf("ikkala xato ham zanjirda bo'lishi kerak: %v", err)
		}
	})
}

func TestRetry_PermanentStopsImmediately(t *testing.T) {
	errBad := errors.New("noto'g'ri so'rov")
	calls := 0
	err := Retry(context.Background(), noJitter(5), func(ctx context.Context) error {
		calls++
		return Permanent(errBad)
	})
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
	if !errors.Is(err, errBad) {
		t.Errorf("asl xato qaytishi kerak: %v", err)
	}
}

func TestPermanent_Nil(t *testing.T) {
	if Permanent(nil) != nil { // nil o'ralmasligi kerak
		t.Fatal("Permanent(nil) nil bo'lishi kerak")
	}
}

// TestRetry_ContextTimeout — 250ms timeout: 100ms + (200ms kutish o'rtasida) to'xtaydi.
func TestRetry_ContextTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
		defer cancel()

		calls := 0
		start := time.Now()
		err := Retry(ctx, noJitter(100), func(ctx context.Context) error {
			calls++
			return errors.New("xato")
		})

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("DeadlineExceeded kutilgan edi: %v", err)
		}
		if calls != 2 { // 0ms: 1-urinish, 100ms: 2-urinish, 300ms da 3-chi bo'lardi — lekin 250ms da timeout
			t.Errorf("calls = %d, want 2", calls)
		}
		if elapsed := time.Since(start); elapsed != 250*time.Millisecond {
			t.Errorf("to'xtash vaqti = %v, want 250ms", elapsed)
		}
	})
}

// TestRetry_ZeroAttempts — noto'g'ri sozlama (0) bo'lsa ham kamida bir marta urinadi.
func TestRetry_ZeroAttempts(t *testing.T) {
	calls := 0
	_ = Retry(context.Background(), RetryPolicy{}, func(ctx context.Context) error {
		calls++
		return errors.New("x")
	})
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}
