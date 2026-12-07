// Package repository — ma'lumotlarni SAQLASH qatlami.
//
// Repository vazifasi faqat bitta: ma'lumotni saqlash va olish (CRUD).
// Unda biznes qoidalari (validatsiya, filtrlash mantig'i) YO'Q — ular service'da.
// Bugun xotirada (map) saqlaymiz. Ertaga PostgreSQL ga o'tsak, faqat shu paket o'zgaradi:
// service va handler hech narsani sezmaydi (chunki ular interfeys orqali ishlaydi).
package repository

import (
	"context" // context.Context — so'rov bekor qilinganini bilish uchun
	"sync"    // sync.RWMutex — map'ni parallel murojaatdan himoyalash uchun

	"day-34/internal/domain" // o'z modulimizdagi paket: "modul nomi/papka yo'li"
)

// MemoryBookRepository — kitoblarni xotirada (map) saqlaydigan repository.
// Dastur to'xtasa ma'lumotlar yo'qoladi — o'rganish va testlar uchun ideal.
type MemoryBookRepository struct {
	mu     sync.RWMutex          // mu — o'qish/yozish qulfi: ko'p o'quvchi YOKI bitta yozuvchi
	books  map[int64]domain.Book // books — ID => kitob
	nextID int64                 // nextID — oxirgi berilgan ID (avtomatik oshib boradi, SQL dagi AUTOINCREMENT kabi)
}

// NewMemoryBookRepository — tayyor (map'i yaratilgan) repository qaytaradi.
func NewMemoryBookRepository() *MemoryBookRepository {
	return &MemoryBookRepository{books: make(map[int64]domain.Book)} // nil map ga yozish panic beradi — make shart
}

// Create — yangi kitobni saqlaydi va unga ID beradi.
// Kitob QIYMAT sifatida keladi va qaytadi (nusxa) — tashqaridagi o'zgarishlar ichkariga ta'sir qilmaydi.
func (r *MemoryBookRepository) Create(ctx context.Context, b domain.Book) (domain.Book, error) {
	// ctx.Err() — context bekor qilingan (yoki vaqti tugagan) bo'lsa xato qaytaradi.
	// Haqiqiy bazada bu so'rovni to'xtatadi; bu yerda ham shu odatni o'rganamiz.
	if err := ctx.Err(); err != nil {
		return domain.Book{}, err // domain.Book{} — bo'sh (nol qiymatli) kitob
	}

	r.mu.Lock()         // YOZISH qulfi: boshqa hech kim o'qiy ham, yoza ham olmaydi
	defer r.mu.Unlock() // funksiyadan chiqqanda qulfni ochamiz (return qayerda bo'lmasin)

	r.nextID++        // ID ni bittaga oshiramiz: 1, 2, 3, ...
	b.ID = r.nextID   // kitobga ID beramiz (b — nusxa, shuning uchun bemalol o'zgartiramiz)
	r.books[b.ID] = b // map'ga saqlaymiz
	return b, nil     // ID li kitobni qaytaramiz
}

// GetByID — ID bo'yicha bitta kitob.
func (r *MemoryBookRepository) GetByID(ctx context.Context, id int64) (domain.Book, error) {
	if err := ctx.Err(); err != nil {
		return domain.Book{}, err
	}

	r.mu.RLock()         // O'QISH qulfi: bir vaqtda ko'p goroutine o'qiy oladi
	defer r.mu.RUnlock() // o'qish qulfini ochish

	b, ok := r.books[id] // "comma ok" idiomasi: ok=false bo'lsa kalit yo'q
	if !ok {
		return domain.Book{}, domain.ErrNotFound // domain'dagi umumiy xatoni qaytaramiz
	}
	return b, nil
}

// List — barcha kitoblar. Tartib KAFOLATLANMAYDI (map tartibsiz) — tartiblash service'ning ishi.
func (r *MemoryBookRepository) List(ctx context.Context) ([]domain.Book, error) {
	if err := ctx.Err(); err != nil {
		return nil, err // slice uchun nol qiymat — nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	// make([]T, 0, n) — uzunligi 0, sig'imi n bo'lgan slice. append qayta xotira ajratmaydi.
	out := make([]domain.Book, 0, len(r.books))
	for _, b := range r.books { // map bo'ylab aylanish — har safar boshqa tartibda!
		out = append(out, b) // nusxasini qo'shamiz
	}
	return out, nil
}

// Update — mavjud kitobni to'liq almashtiradi.
func (r *MemoryBookRepository) Update(ctx context.Context, b domain.Book) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.books[b.ID]; !ok { // qiymat kerak emas (_), faqat bor-yo'qligi
		return domain.ErrNotFound
	}
	r.books[b.ID] = b // yangi qiymat bilan almashtiramiz
	return nil
}

// Delete — kitobni o'chiradi.
func (r *MemoryBookRepository) Delete(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.books[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.books, id) // delete — map'dan kalitni o'chiradigan o'rnatilgan (builtin) funksiya
	return nil
}
