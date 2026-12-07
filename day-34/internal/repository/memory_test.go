package repository

import (
	"context" // context.Background, context.WithCancel
	"errors"  // errors.Is
	"sync"    // sync.WaitGroup
	"testing"

	"day-34/internal/domain"
)

// TestMemoryRepository_CRUD — yaratish → o'qish → yangilash → o'chirish to'liq sikli.
func TestMemoryRepository_CRUD(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryBookRepository()

	// CREATE
	b, err := repo.Create(ctx, domain.Book{Title: "Go", Author: "Pike", Year: 2012})
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != 1 { // birinchi kitob ID si 1 bo'lishi kerak
		t.Fatalf("ID = %d, want 1", b.ID)
	}

	// READ
	got, err := repo.GetByID(ctx, b.ID)
	if err != nil || got.Title != "Go" {
		t.Fatalf("GetByID = %+v, %v", got, err)
	}

	// UPDATE
	got.Title = "Go 2"
	if err := repo.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	if again, _ := repo.GetByID(ctx, b.ID); again.Title != "Go 2" {
		t.Errorf("yangilanmadi: %q", again.Title)
	}

	// DELETE
	if err := repo.Delete(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetByID(ctx, b.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("o'chirilgandan keyin ErrNotFound kutilgan edi, keldi: %v", err)
	}
}

// TestMemoryRepository_NotFound — mavjud bo'lmagan ID bilan barcha amallar ErrNotFound qaytaradi.
func TestMemoryRepository_NotFound(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryBookRepository()

	if _, err := repo.GetByID(ctx, 99); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID: %v", err)
	}
	if err := repo.Update(ctx, domain.Book{ID: 99}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Update: %v", err)
	}
	if err := repo.Delete(ctx, 99); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Delete: %v", err)
	}
}

// TestMemoryRepository_CanceledContext — bekor qilingan context bilan hech narsa saqlanmaydi.
func TestMemoryRepository_CanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // darhol bekor qilamiz

	repo := NewMemoryBookRepository()
	if _, err := repo.Create(ctx, domain.Book{Title: "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("context.Canceled kutilgan edi, keldi: %v", err)
	}
	if books, _ := repo.List(context.Background()); len(books) != 0 {
		t.Errorf("hech narsa saqlanmasligi kerak edi, %d ta bor", len(books))
	}
}

// TestMemoryRepository_ConcurrentCreate — 100 goroutine bir vaqtda yaratadi: ID'lar takrorlanmasligi kerak.
// "go test -race" bilan ishga tushiring.
func TestMemoryRepository_ConcurrentCreate(t *testing.T) {
	repo := NewMemoryBookRepository()
	const n = 100

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex             // seen map'ini himoyalash uchun
		seen = make(map[int64]bool) // seen — berilgan ID'lar to'plami
	)
	for range n { // Go 1.22+: "n marta takrorla" (indeks kerak emas)
		wg.Go(func() {
			b, err := repo.Create(context.Background(), domain.Book{Title: "t"})
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			seen[b.ID] = true
			mu.Unlock()
		})
	}
	wg.Wait()

	if len(seen) != n { // ID'lar noyob bo'lsa, map'da aynan n ta kalit bo'ladi
		t.Errorf("%d ta noyob ID kutilgan edi, %d ta keldi", n, len(seen))
	}
}
