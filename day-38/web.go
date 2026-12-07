// Bu faylda kutubxona veb-sayti: ma'lumotlar va HTTP handler'lar.
package main

import (
	"net/http" // HTTP
	"slices"   // slices.IndexFunc
	"strconv"  // strconv.Atoi
	"strings"  // strings.Contains, strings.ToLower
	"time"     // time.Date, time.Now
)

// Book — kitob (Kun 34 dagidan biroz boyroq: narx, sana, teglar, tavsif).
type Book struct {
	ID          int
	Title       string
	Author      string
	Price       int       // Price — so'mda (pul uchun float ishlatmang: 0.1+0.2 != 0.3)
	Published   time.Time // Published — nashr sanasi
	Tags        []string  // Tags — teglar ro'yxati
	Description string    // Description — tavsif (ichida HTML bo'lsa ham MATN sifatida chiqadi)
}

// sampleBooks — demo ma'lumotlar.
func sampleBooks() []Book {
	// Maydon nomlarisiz literal: qiymatlar struct'dagi TARTIBDA (ID, Title, Author, Price, Published, Tags, Description).
	return []Book{
		{1, "O'tkan kunlar", "Abdulla Qodiriy", 45000, time.Date(1926, 1, 1, 0, 0, 0, 0, time.UTC), []string{"roman", "klassika"}, "O'zbek adabiyotining birinchi romani."},
		{2, "Kecha va kunduz", "Cho'lpon", 52000, time.Date(1936, 1, 1, 0, 0, 0, 0, time.UTC), []string{"roman"}, "Jadid davri haqida."},
		{3, "The Go Programming Language", "Alan Donovan", 189000, time.Date(2015, 10, 26, 0, 0, 0, 0, time.UTC), []string{"go", "dasturlash"}, "<b>Go</b> bo'yicha eng mashhur kitob. <script>alert('xss')</script>"},
	}
}

// Site — sayt holati: shablonlar va kitoblar.
type Site struct {
	renderer *Renderer
	books    []Book
	now      func() time.Time
}

// NewSite — sayt yaratadi.
func NewSite(r *Renderer, books []Book, now func() time.Time) *Site {
	return &Site{renderer: r, books: books, now: now}
}

// Routes — marshrutlar.
func (s *Site) Routes() (http.Handler, error) {
	static, err := staticHandler()
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", static)        // "/static/" — oxiridagi "/" => shu prefiks bilan boshlanadigan HAMMA yo'llar
	mux.HandleFunc("GET /{$}", s.index)       // {$} — FAQAT aynan "/" (aks holda "/" hamma yo'lni ushlaydi)
	mux.HandleFunc("GET /books/{id}", s.book) // bitta kitob
	mux.HandleFunc("GET /search", s.search)   // qidiruv
	return mux, nil
}

// base — barcha sahifalar uchun umumiy maydonlar.
func (s *Site) base(r *http.Request) pageData {
	return pageData{Query: r.URL.Query().Get("q"), Year: s.now().Year()}
}

// index — GET /
func (s *Site) index(w http.ResponseWriter, r *http.Request) {
	data := s.base(r)
	data.Books = s.books
	s.renderer.Render(w, http.StatusOK, "index.html", data)
}

// book — GET /books/{id}
func (s *Site) book(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	// slices.IndexFunc — shart bajarilgan BIRINCHI elementning indeksi, topilmasa -1.
	i := slices.IndexFunc(s.books, func(b Book) bool { return b.ID == id })
	if err != nil || i < 0 {
		http.NotFound(w, r) // 404 — oddiy matnli javob
		return
	}
	data := s.base(r)
	data.Book = &s.books[i] // slice elementining manzili
	s.renderer.Render(w, http.StatusOK, "book.html", data)
}

// search — GET /search?q=...
func (s *Site) search(w http.ResponseWriter, r *http.Request) {
	data := s.base(r)
	q := strings.ToLower(strings.TrimSpace(data.Query)) // katta-kichik harfni farqlamaslik uchun
	if q != "" {
		for _, b := range s.books {
			if strings.Contains(strings.ToLower(b.Title), q) || strings.Contains(strings.ToLower(b.Author), q) {
				data.Books = append(data.Books, b)
			}
		}
	}
	s.renderer.Render(w, http.StatusOK, "search.html", data)
}
