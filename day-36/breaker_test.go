package main

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

var errFail = errors.New("servis xatosi")

func fail() error    { return errFail } // doim xato
func succeed() error { return nil }     // doim muvaffaqiyat

// TestBreaker_FullCycle — CLOSED → OPEN → HALF-OPEN → CLOSED to'liq sikli.
// time.Sleep soxta vaqtda — test bir zumda tugaydi.
func TestBreaker_FullCycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cb := NewCircuitBreaker(3, 10*time.Second)

		var transitions []string // holat o'zgarishlarini yozib boramiz (spy)
		cb.OnStateChange(func(from, to State) { transitions = append(transitions, from.String()+"→"+to.String()) })

		// 1. 2 ta xato — hali CLOSED (chegara 3).
		_ = cb.Execute(fail)
		_ = cb.Execute(fail)
		if cb.State() != StateClosed {
			t.Fatalf("2 xatodan keyin closed bo'lishi kerak, holat: %s", cb.State())
		}

		// 2. 3-xato — OPEN.
		_ = cb.Execute(fail)
		if cb.State() != StateOpen {
			t.Fatalf("3 xatodan keyin open bo'lishi kerak, holat: %s", cb.State())
		}

		// 3. OPEN da op CHAQIRILMAYDI.
		called := false
		err := cb.Execute(func() error { called = true; return nil })
		if !errors.Is(err, ErrCircuitOpen) || called {
			t.Fatalf("open holatda rad etilishi kerak: err=%v called=%v", err, called)
		}

		// 4. 10 soniya o'tadi (soxta vaqtda — darhol). Keyingi so'rov HALF-OPEN sinovi, muvaffaqiyatli => CLOSED.
		time.Sleep(10 * time.Second)
		if err := cb.Execute(succeed); err != nil {
			t.Fatalf("sinov so'rovi o'tishi kerak edi: %v", err)
		}
		if cb.State() != StateClosed {
			t.Fatalf("muvaffaqiyatli sinovdan keyin closed, holat: %s", cb.State())
		}

		want := []string{"closed→open", "open→half-open", "half-open→closed"}
		if len(transitions) != len(want) {
			t.Fatalf("o'tishlar: %v, want %v", transitions, want)
		}
		for i := range want {
			if transitions[i] != want[i] {
				t.Errorf("o'tish %d: %s, want %s", i, transitions[i], want[i])
			}
		}
	})
}

// TestBreaker_HalfOpenFailureReopens — sinov so'rovi muvaffaqiyatsiz bo'lsa — yana OPEN, taymer qaytadan.
func TestBreaker_HalfOpenFailureReopens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cb := NewCircuitBreaker(1, time.Second)
		_ = cb.Execute(fail) // 1 xato => OPEN

		time.Sleep(time.Second)
		_ = cb.Execute(fail) // HALF-OPEN sinovi muvaffaqiyatsiz => yana OPEN
		if cb.State() != StateOpen {
			t.Fatalf("holat: %s, want open", cb.State())
		}

		time.Sleep(500 * time.Millisecond) // yarim soniya — hali erta
		if err := cb.Execute(succeed); !errors.Is(err, ErrCircuitOpen) {
			t.Fatalf("taymer qaytadan boshlanishi kerak edi: %v", err)
		}
	})
}

// TestBreaker_SuccessResetsFailures — xatolar KETMA-KET bo'lishi kerak: orada muvaffaqiyat hisobni nollaydi.
func TestBreaker_SuccessResetsFailures(t *testing.T) {
	cb := NewCircuitBreaker(3, time.Second)
	_ = cb.Execute(fail)
	_ = cb.Execute(fail)
	_ = cb.Execute(succeed) // hisob nolga
	_ = cb.Execute(fail)
	_ = cb.Execute(fail)
	if cb.State() != StateClosed {
		t.Fatalf("ketma-ket emas — closed bo'lishi kerak, holat: %s", cb.State())
	}
}

// TestBreaker_HalfOpenAllowsOnlyOneProbe — HALF-OPEN da faqat BITTA sinov so'rovi o'tadi.
func TestBreaker_HalfOpenAllowsOnlyOneProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cb := NewCircuitBreaker(1, time.Second)
		_ = cb.Execute(fail)
		time.Sleep(time.Second)

		release := make(chan struct{}) // sinov so'rovini "ushlab turish" uchun
		go func() {
			_ = cb.Execute(func() error { <-release; return nil }) // sinov so'rovi — release yopilguncha kutadi
		}()
		synctest.Wait() // pufakdagi barcha goroutine'lar bloklanguncha kutamiz (sinov so'rovi ichkarida)

		if err := cb.Execute(succeed); !errors.Is(err, ErrCircuitOpen) {
			t.Errorf("ikkinchi so'rov rad etilishi kerak edi: %v", err)
		}
		close(release) // sinov so'rovini qo'yib yuboramiz
		synctest.Wait()
		if cb.State() != StateClosed {
			t.Errorf("holat: %s, want closed", cb.State())
		}
	})
}

// TestBreaker_Concurrent — ko'p goroutine bir vaqtda. -race bilan data race yo'qligini tekshiradi.
func TestBreaker_Concurrent(t *testing.T) {
	cb := NewCircuitBreaker(5, time.Millisecond)
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Go(func() {
			if i%2 == 0 {
				_ = cb.Execute(fail)
			} else {
				_ = cb.Execute(succeed)
			}
			_ = cb.State()
		})
	}
	wg.Wait()
}

func TestState_String(t *testing.T) {
	cases := map[State]string{StateClosed: "closed", StateOpen: "open", StateHalfOpen: "half-open", State(42): "unknown"}
	for s, want := range cases {
		if s.String() != want {
			t.Errorf("State(%d).String() = %q, want %q", int(s), s.String(), want)
		}
	}
}
