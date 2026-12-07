package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newTestQueue — log'larsiz, tez backoff'li navbat.
func newTestQueue(workers, maxAttempts int) *Queue {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewQueue(QueueConfig{Workers: workers, Buffer: 100, MaxAttempts: maxAttempts, Backoff: time.Millisecond}, logger)
}

// shutdown — testlar uchun yordamchi: 2 soniyada to'xtashi kerak.
func shutdown(t *testing.T, q *Queue) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := q.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestQueue_ProcessesAllJobs(t *testing.T) {
	q := newTestQueue(4, 1)
	var count atomic.Int32
	q.Register("inc", func(ctx context.Context, job Job) error { count.Add(1); return nil })
	q.Start(context.Background())

	for range 100 {
		if _, err := q.Enqueue(context.Background(), Job{Type: "inc"}); err != nil {
			t.Fatal(err)
		}
	}
	shutdown(t, q) // Shutdown navbatdagi HAMMA vazifalar bajarilishini kutadi

	if got := count.Load(); got != 100 {
		t.Errorf("bajarildi = %d, want 100", got)
	}
}

func TestQueue_RetriesUntilSuccess(t *testing.T) {
	q := newTestQueue(1, 5)
	var attempts atomic.Int32
	q.Register("flaky", func(ctx context.Context, job Job) error {
		if attempts.Add(1) < 3 { // 1 va 2 — xato, 3 — muvaffaqiyat
			return errors.New("vaqtinchalik")
		}
		return nil
	})
	q.Start(context.Background())
	_, _ = q.Enqueue(context.Background(), Job{Type: "flaky"})
	shutdown(t, q)

	processed, retries, dead := q.Stats()
	if attempts.Load() != 3 || processed != 1 || retries != 2 || dead != 0 {
		t.Errorf("attempts=%d processed=%d retries=%d dead=%d", attempts.Load(), processed, retries, dead)
	}
}

func TestQueue_DeadLetter(t *testing.T) {
	q := newTestQueue(2, 3)
	q.Register("always_fail", func(ctx context.Context, job Job) error { return errors.New("doim xato") })
	q.Register("panics", func(ctx context.Context, job Job) error { panic("kutilmagan holat") })
	q.Start(context.Background())

	_, _ = q.Enqueue(context.Background(), Job{ID: "a", Type: "always_fail"})
	_, _ = q.Enqueue(context.Background(), Job{ID: "b", Type: "panics"})
	_, _ = q.Enqueue(context.Background(), Job{ID: "c", Type: "unknown"})
	shutdown(t, q)

	dead := q.DeadLetters()
	if len(dead) != 3 {
		t.Fatalf("DLQ = %d ta, want 3: %+v", len(dead), dead)
	}
	byID := map[string]FailedJob{} // ID bo'yicha qidirish oson bo'lsin (tartib kafolatlanmagan — worker'lar parallel)
	for _, f := range dead {
		byID[f.Job.ID] = f
	}
	if f := byID["a"]; f.Attempts != 3 {
		t.Errorf("a: attempts = %d, want 3", f.Attempts)
	}
	if f := byID["b"]; !strings.Contains(f.Err.Error(), "panic: kutilmagan holat") {
		t.Errorf("b: panic xatoga aylanmagan: %v", f.Err)
	}
	if f := byID["c"]; f.Attempts != 0 || !strings.Contains(f.Err.Error(), "handler yo'q") {
		t.Errorf("c: %+v", f)
	}
}

func TestQueue_EnqueueAfterShutdown(t *testing.T) {
	q := newTestQueue(1, 1)
	q.Start(context.Background())
	shutdown(t, q)

	if _, err := q.Enqueue(context.Background(), Job{Type: "x"}); !errors.Is(err, ErrQueueClosed) {
		t.Fatalf("ErrQueueClosed kutilgan edi: %v", err)
	}
	shutdown(t, q) // ikkinchi Shutdown — xavfsiz
}

// TestQueue_EnqueueBlocksWhenFull — navbat to'la bo'lsa Enqueue kutadi va ctx bilan voz kechadi (backpressure).
func TestQueue_EnqueueBlocksWhenFull(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	q := NewQueue(QueueConfig{Workers: 1, Buffer: 1, MaxAttempts: 1}, logger) // bufer = 1, worker'lar ishga TUSHIRILMAGAN

	if _, err := q.Enqueue(context.Background(), Job{Type: "x"}); err != nil { // buferni to'ldiramiz
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := q.Enqueue(ctx, Job{Type: "x"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("to'la navbatda DeadlineExceeded kutilgan edi: %v", err)
	}
}

// TestQueue_ShutdownTimeout — vazifa juda uzoq ishlasa, Shutdown ctx muddati bilan qaytadi.
func TestQueue_ShutdownTimeout(t *testing.T) {
	q := newTestQueue(1, 1)
	release := make(chan struct{})
	q.Register("slow", func(ctx context.Context, job Job) error { <-release; return nil })
	q.Start(context.Background())
	_, _ = q.Enqueue(context.Background(), Job{Type: "slow"})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := q.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("DeadlineExceeded kutilgan edi: %v", err)
	}
	close(release) // vazifani qo'yib yuboramiz — goroutine "oqib" qolmasin
	shutdown(t, q) // endi to'liq tugaydi
}

// TestQueue_WorkerContextCancel — worker context'i bekor qilinsa, qayta urinishlar to'xtaydi va vazifa DLQ ga tushadi.
func TestQueue_WorkerContextCancel(t *testing.T) {
	q := NewQueue(QueueConfig{Workers: 1, Buffer: 1, MaxAttempts: 100, Backoff: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	q.Register("fail", func(ctx context.Context, job Job) error { return errors.New("xato") })

	ctx, cancel := context.WithCancel(context.Background())
	q.Start(ctx)
	_, _ = q.Enqueue(context.Background(), Job{Type: "fail"})
	time.Sleep(20 * time.Millisecond) // worker 1-urinishni qilib, 1 soatlik backoff'ga kirsin
	cancel()                          // keskin to'xtatish
	shutdown(t, q)

	dead := q.DeadLetters()
	if len(dead) != 1 || !errors.Is(dead[0].Err, context.Canceled) {
		t.Fatalf("context.Canceled bilan DLQ kutilgan edi: %+v", dead)
	}
}
