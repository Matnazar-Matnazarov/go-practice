package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"day-34/internal/domain"
	"day-34/internal/repository" // testda haqiqiy memory repo'ni ishlatamiz — u tez va oddiy
)

// fixedTime — testlardagi "hozirgi vaqt". fixedNow uni qaytaradi (soatni "muzlatamiz").
var fixedTime = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func fixedNow() time.Time { return fixedTime }

// newTestService — har test uchun toza service (yordamchi).
func newTestService(t *testing.T) *BookService {
	t.Helper()
	return NewBookService(repository.NewMemoryBookRepository(), fixedNow)
}

// failingRepo — STUB: barcha metodlari bitta xatoni qaytaradi ("baza ishlamay qoldi").
// BookRepository interfeysini to'liq bajarishi uchun 5 ta metod ham yozilishi shart.
type failingRepo struct{ err error }

func (f failingRepo) Create(context.Context, domain.Book) (domain.Book, error) {
	return domain.Book{}, f.err
}
func (f failingRepo) GetByID(context.Context, int64) (domain.Book, error) {
	return domain.Book{}, f.err
}
func (f failingRepo) List(context.Context) ([]domain.Book, error) { return nil, f.err }
func (f failingRepo) Update(context.Context, domain.Book) error   { return f.err }
func (f failingRepo) Delete(context.Context, int64) error         { return f.err }

func TestCreate_TrimsAndSetsCreatedAt(t *testing.T) {
	svc := newTestService(t)

	b, err := svc.Create(context.Background(), BookInput{Title: "  Go  ", Author: " Pike ", Year: 2012})
	if err != nil {
		t.Fatal(err)
	}
	if b.Title != "Go" || b.Author != "Pike" { // bo'shliqlar olib tashlanganmi?
		t.Errorf("tozalanmagan: %+v", b)
	}
	if !b.CreatedAt.Equal(fixedTime) { // time.Time ni == bilan emas, Equal bilan solishtirish to'g'ri
		t.Errorf("CreatedAt = %v, want %v", b.CreatedAt, fixedTime)
	}
}

func TestCreate_Validation(t *testing.T) {
	svc := newTestService(t)

	_, err := svc.Create(context.Background(), BookInput{Title: "", Author: "X", Year: 2000})

	var vErr *domain.ValidationError
	if !errors.As(err, &vErr) || vErr.Field != "title" {
		t.Fatalf("title bo'yicha ValidationError kutilgan edi, keldi: %v", err)
	}
}

func TestList_FilterAndSort(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	// 4 ta kitob: 2 tasi Qodiriyniki.
	// Maydon nomlarisiz (unkeyed) literal: qiymatlar struct maydonlari TARTIBIDA beriladi (Title, Author, Year).
	// Qisqa, lekin struct'ga yangi maydon qo'shilsa buziladi — production kodda nomli yozish afzal.
	for _, in := range []BookInput{
		{"A", "Abdulla Qodiriy", 1926},
		{"B", "Cho'lpon", 1934},
		{"C", "abdulla qodiriy", 1929}, // kichik harf bilan — filtr baribir topishi kerak
		{"D", "Oybek", 1940},
	} {
		if _, err := svc.Create(ctx, in); err != nil {
			t.Fatal(err)
		}
	}

	all, err := svc.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range all { // ID bo'yicha tartiblanganmi? 1, 2, 3, 4
		if b.ID != int64(i+1) {
			t.Fatalf("tartib buzilgan: %d-o'rinda ID=%d", i, b.ID)
		}
	}

	filtered, _ := svc.List(ctx, "ABDULLA QODIRIY") // katta harf bilan
	if len(filtered) != 2 {
		t.Fatalf("2 ta kitob kutilgan edi, %d ta keldi", len(filtered))
	}
}

func TestUpdate_KeepsIDAndCreatedAt(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()

	created, _ := svc.Create(ctx, BookInput{"Eski", "Muallif", 2000})
	updated, err := svc.Update(ctx, created.ID, BookInput{"Yangi", "Muallif", 2001})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != created.ID || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("ID yoki CreatedAt o'zgarib ketdi: %+v", updated)
	}
	if updated.Title != "Yangi" {
		t.Errorf("Title = %q", updated.Title)
	}
}

func TestUpdate_NotFound(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.Update(context.Background(), 42, BookInput{"T", "A", 2000})
	if !errors.Is(err, domain.ErrNotFound) { // service %w bilan o'ragan, lekin errors.Is baribir topadi
		t.Fatalf("ErrNotFound kutilgan edi, keldi: %v", err)
	}
}

func TestRepositoryErrorIsWrapped(t *testing.T) {
	dbErr := errors.New("baza bilan aloqa uzildi")
	svc := NewBookService(failingRepo{err: dbErr}, fixedNow)

	_, err := svc.List(context.Background(), "")

	if !errors.Is(err, dbErr) { // asl xato saqlanganmi?
		t.Fatalf("asl xato yo'qolgan: %v", err)
	}
	if err.Error() != "list books: baza bilan aloqa uzildi" { // kontekst qo'shilganmi?
		t.Errorf("xato matni: %q", err.Error())
	}
}
