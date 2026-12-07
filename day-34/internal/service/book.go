// Package service — BIZNES MANTIQ (use case) qatlami.
//
// Service nima qiladi?
//   - Kiruvchi ma'lumotni tozalaydi va tekshiradi (validatsiya).
//   - Biznes qoidalarini qo'llaydi (masalan: yaratilgan vaqtni o'rnatish, filtrlash, tartiblash).
//   - Repository'ni chaqiradi.
//
// Service NIMANI bilmaydi?
//   - HTTP ni (status kod, JSON, header) — bu handler ishi.
//   - Ma'lumot QAYERDA saqlanishini (map, PostgreSQL, Redis) — bu repository ishi.
package service

import (
	"cmp"     // cmp.Compare — ikki qiymatni solishtirish (-1, 0, +1)
	"context" // context.Context — har bir so'rov bilan birga uzatiladi
	"fmt"     // fmt.Errorf — xatoga kontekst qo'shish
	"slices"  // slices.SortFunc — slice'ni tartiblash (Go 1.21+)
	"strings" // strings.TrimSpace, strings.EqualFold
	"time"    // time.Time

	"day-34/internal/domain" // domain turlari va xatolari
)

// BookRepository — service'ga kerak bo'lgan saqlash imkoniyatlari.
//
// MUHIM: interfeys ISHLATUVCHI (service) tomonda e'lon qilingan, repository paketida emas!
// Bu Go'ning odatiy uslubi: "interfeysni kerak bo'lgan joyda e'lon qil".
// Natija: service repository paketini IMPORT QILMAYDI — qatlamlar bir-biriga bog'lanmaydi.
type BookRepository interface {
	Create(ctx context.Context, b domain.Book) (domain.Book, error)
	GetByID(ctx context.Context, id int64) (domain.Book, error)
	List(ctx context.Context) ([]domain.Book, error)
	Update(ctx context.Context, b domain.Book) error
	Delete(ctx context.Context, id int64) error
}

// BookInput — kitob yaratish/yangilash uchun kiruvchi ma'lumot.
// Nega domain.Book ni to'g'ridan-to'g'ri olmaymiz? Chunki mijoz ID va CreatedAt ni
// O'ZI bera olmasligi kerak — ularni tizim belgilaydi. Input faqat ruxsat etilgan maydonlarni oladi.
type BookInput struct {
	Title  string // Title — kitob nomi
	Author string // Author — muallif
	Year   int    // Year — nashr yili
}

// BookService — kitoblar bilan ishlash biznes mantig'i.
type BookService struct {
	repo BookRepository   // repo — saqlash (interfeys!)
	now  func() time.Time // now — vaqt manbai. FUNKSIYA turi: testda o'z funksiyamizni beramiz
}

// NewBookService — servis yaratadi. now ga odatda time.Now beriladi (funksiyaning o'zi, chaqiruvi emas!).
func NewBookService(repo BookRepository, now func() time.Time) *BookService {
	return &BookService{repo: repo, now: now}
}

// normalize — kiruvchi matnlarni tozalab, domain.Book yasaydi.
// Kichik harf bilan boshlangan => paket ichidagi yordamchi (private).
func normalize(in BookInput) domain.Book {
	return domain.Book{
		Title:  strings.TrimSpace(in.Title),  // "  Go  " => "Go"
		Author: strings.TrimSpace(in.Author), // bo'shliqlarni olib tashlaymiz
		Year:   in.Year,                      // son — o'zgarishsiz
	}
}

// Create — yangi kitob qo'shadi.
func (s *BookService) Create(ctx context.Context, in BookInput) (domain.Book, error) {
	b := normalize(in)                   // 1. tozalash
	if err := b.Validate(); err != nil { // 2. domain qoidalarini tekshirish
		return domain.Book{}, err //    ValidationError'ni o'ramasdan qaytaramiz — handler uni taniydi
	}
	b.CreatedAt = s.now().UTC() // 3. tizim belgilaydigan maydon. UTC — vaqt zonasi chalkashligisiz

	created, err := s.repo.Create(ctx, b) // 4. saqlash
	if err != nil {
		// %w — asl xatoni saqlaydi, "create book:" — qayerda xato bo'lganini aytadi.
		return domain.Book{}, fmt.Errorf("create book: %w", err)
	}
	return created, nil
}

// Get — bitta kitob.
func (s *BookService) Get(ctx context.Context, id int64) (domain.Book, error) {
	b, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Book{}, fmt.Errorf("get book %d: %w", id, err) // ErrNotFound %w ichida saqlanadi
	}
	return b, nil
}

// List — kitoblar ro'yxati. author bo'sh bo'lmasa — faqat shu muallifnikilar.
// Natija DOIM ID bo'yicha o'sish tartibida (API foydalanuvchisi barqaror tartibni kutadi).
func (s *BookService) List(ctx context.Context, author string) ([]domain.Book, error) {
	all, err := s.repo.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list books: %w", err)
	}

	author = strings.TrimSpace(author) // filtrni ham tozalaymiz
	if author != "" {
		// slices.DeleteFunc — shart true bo'lgan elementlarni o'chiradi va yangi uzunlikdagi slice qaytaradi.
		// strings.EqualFold — katta/kichik harfni farqlamasdan solishtiradi: "ALI" == "ali".
		all = slices.DeleteFunc(all, func(b domain.Book) bool {
			return !strings.EqualFold(b.Author, author) // muallif mos KELMASA — o'chiramiz
		})
	}

	// slices.SortFunc — o'zimiz bergan solishtirish funksiyasi bo'yicha tartiblaydi.
	// cmp.Compare(a, b): a<b => -1, a==b => 0, a>b => +1.
	slices.SortFunc(all, func(a, b domain.Book) int { return cmp.Compare(a.ID, b.ID) })
	return all, nil
}

// Update — kitob ma'lumotlarini yangilaydi. ID va CreatedAt O'ZGARMAYDI.
func (s *BookService) Update(ctx context.Context, id int64, in BookInput) (domain.Book, error) {
	existing, err := s.repo.GetByID(ctx, id) // avval mavjudligini tekshiramiz va eski qiymatni olamiz
	if err != nil {
		return domain.Book{}, fmt.Errorf("update book %d: %w", id, err)
	}

	updated := normalize(in)               // yangi qiymatlar
	updated.ID = existing.ID               // ID — eskisi
	updated.CreatedAt = existing.CreatedAt // yaratilgan vaqt — eskisi
	if err := updated.Validate(); err != nil {
		return domain.Book{}, err
	}

	if err := s.repo.Update(ctx, updated); err != nil {
		return domain.Book{}, fmt.Errorf("update book %d: %w", id, err)
	}
	return updated, nil
}

// Delete — kitobni o'chiradi.
func (s *BookService) Delete(ctx context.Context, id int64) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete book %d: %w", id, err)
	}
	return nil
}
