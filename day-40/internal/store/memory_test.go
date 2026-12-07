package store

import (
	"context"
	"errors"
	"sync"
	"testing"

	"day-40/internal/shortener"
)

func TestMemory_SaveGet(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	if err := m.Save(ctx, shortener.Link{Code: "abc", URL: "https://a.uz"}); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(ctx, shortener.Link{Code: "abc", URL: "https://boshqa.uz"}); !errors.Is(err, shortener.ErrCodeTaken) {
		t.Fatalf("ErrCodeTaken kutilgan edi: %v", err)
	}
	l, err := m.Get(ctx, "abc")
	if err != nil || l.URL != "https://a.uz" { // birinchisi saqlanib qolgan
		t.Fatalf("Get = %+v, %v", l, err)
	}
	if _, err := m.Get(ctx, "yoq"); !errors.Is(err, shortener.ErrNotFound) {
		t.Fatalf("ErrNotFound kutilgan edi: %v", err)
	}
	if err := m.IncrementClicks(ctx, "yoq"); !errors.Is(err, shortener.ErrNotFound) {
		t.Fatalf("ErrNotFound kutilgan edi: %v", err)
	}
}

// TestMemory_ConcurrentClicks — 1000 parallel bosish: birortasi ham yo'qolmasligi kerak.
func TestMemory_ConcurrentClicks(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	_ = m.Save(ctx, shortener.Link{Code: "hot"})

	var wg sync.WaitGroup
	for range 1000 {
		wg.Go(func() { _ = m.IncrementClicks(ctx, "hot") })
	}
	wg.Wait()

	l, _ := m.Get(ctx, "hot")
	if l.Clicks != 1000 {
		t.Errorf("Clicks = %d, want 1000 (race condition!)", l.Clicks)
	}
}

func TestMemory_CanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := NewMemory().Save(ctx, shortener.Link{Code: "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("context.Canceled kutilgan edi: %v", err)
	}
}
