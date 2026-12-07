// Package httpapi — TRANSPORT qatlami: HTTP so'rovni service chaqiruviga, natijani HTTP javobga aylantiradi.
//
// Handler vazifalari (va FAQAT shular):
//  1. So'rovdan ma'lumot olish (URL parametri, query, JSON tana).
//  2. Service'ni chaqirish.
//  3. Natija yoki xatoni to'g'ri status kod + JSON ga aylantirish.
//
// Handler'da biznes qoidasi YO'Q ("yil 1450 dan katta bo'lsin" — bu service/domain ishi).
package httpapi

import (
	"context"  // context.Context — service interfeysida
	"errors"   // errors.Is, errors.As — xatolarni status kodga moslash uchun
	"log/slog" // slog.Logger — strukturali log (Kun 25)
	"net/http" // HTTP server turlari
	"strconv"  // strconv.ParseInt, FormatInt — string <=> son
	"time"     // time.Time, time.Since

	"day-34/internal/domain"  // domain.Book, domain.ErrNotFound, domain.ValidationError
	"day-34/internal/service" // service.BookInput
)

// BookService — handler'ga kerak bo'lgan service imkoniyatlari (yana interfeys ishlatuvchi tomonda!).
// *service.BookService uni avtomatik bajaradi. Testda esa o'zimizning stub'ni bera olamiz.
type BookService interface {
	Create(ctx context.Context, in service.BookInput) (domain.Book, error)
	Get(ctx context.Context, id int64) (domain.Book, error)
	List(ctx context.Context, author string) ([]domain.Book, error)
	Update(ctx context.Context, id int64, in service.BookInput) (domain.Book, error)
	Delete(ctx context.Context, id int64) error
}

// bookRequest — POST/PUT so'rov tanasining shakli (DTO — Data Transfer Object).
type bookRequest struct {
	Title  string `json:"title"`  // JSON dagi "title" => Title
	Author string `json:"author"` // JSON dagi "author" => Author
	Year   int    `json:"year"`   // JSON dagi "year" => Year
}

// bookResponse — javobdagi kitob shakli. Domain va API shakli ALOHIDA:
// domain'da maydon nomi o'zgarsa, API mijozlari buzilmaydi (va aksincha).
type bookResponse struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Author    string    `json:"author"`
	Year      int       `json:"year"`
	CreatedAt time.Time `json:"created_at"` // time.Time JSON da RFC3339 formatida: "2026-12-07T10:00:00Z"
}

// listResponse — ro'yxat javobi. To'g'ridan-to'g'ri massiv emas, obyekt qaytaramiz:
// kelajakda "page", "total" kabi maydonlarni qo'shish API'ni buzmaydi.
type listResponse struct {
	Books []bookResponse `json:"books"`
	Count int            `json:"count"`
}

// toResponse — domain.Book => bookResponse (qatlamlar orasidagi "tarjima").
func toResponse(b domain.Book) bookResponse {
	return bookResponse{ID: b.ID, Title: b.Title, Author: b.Author, Year: b.Year, CreatedAt: b.CreatedAt}
}

// toInput — bookRequest => service.BookInput.
func (r bookRequest) toInput() service.BookInput {
	return service.BookInput{Title: r.Title, Author: r.Author, Year: r.Year}
}

// Handler — barcha kitob endpoint'larini birlashtiruvchi tur.
type Handler struct {
	svc    BookService  // svc — biznes mantiq
	logger *slog.Logger // logger — xatolarni yozish uchun
}

// New — Handler konstruktori.
func New(svc BookService, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

// Routes — barcha marshrutlarni ro'yxatdan o'tkazib, tayyor http.Handler qaytaradi.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	// Go 1.22+ naqshlari: "METOD /yo'l/{parametr}".
	// {id} — "wildcard": /books/42 da r.PathValue("id") == "42".
	mux.HandleFunc("GET /books", h.listBooks)                                     // ro'yxat
	mux.HandleFunc("POST /books", h.createBook)                                   // yaratish
	mux.HandleFunc("GET /books/{id}", h.getBook)                                  // bittasini olish
	mux.HandleFunc("PUT /books/{id}", h.updateBook)                               // yangilash
	mux.HandleFunc("DELETE /books/{id}", h.deleteBook)                            // o'chirish
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { // server tirikmi? (Kubernetes, load balancer uchun)
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return h.logRequests(mux) // barcha so'rovlar log middleware'idan o'tadi
}

// ---------------- Handler'lar ----------------

// listBooks — GET /books?author=...
func (h *Handler) listBooks(w http.ResponseWriter, r *http.Request) {
	// r.Context() — so'rov context'i: mijoz ulanishni uzsa, u bekor qilinadi.
	books, err := h.svc.List(r.Context(), r.URL.Query().Get("author"))
	if err != nil {
		h.writeServiceError(w, r, err) // xatoni markazlashgan funksiyaga topshiramiz
		return
	}

	// make([]bookResponse, 0, len(books)) — bo'sh bo'lsa ham JSON da null emas, [] chiqadi.
	resp := listResponse{Books: make([]bookResponse, 0, len(books)), Count: len(books)}
	for _, b := range books {
		resp.Books = append(resp.Books, toResponse(b)) // har birini API shakliga o'tkazamiz
	}
	writeJSON(w, http.StatusOK, resp) // 200 OK
}

// createBook — POST /books
func (h *Handler) createBook(w http.ResponseWriter, r *http.Request) {
	var req bookRequest                            // bo'sh DTO
	if err := decodeJSON(w, r, &req); err != nil { // tanani o'qiymiz
		writeError(w, http.StatusBadRequest, err.Error(), "") // 400 — mijoz noto'g'ri JSON yubordi
		return
	}

	b, err := h.svc.Create(r.Context(), req.toInput())
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	// REST qoidasi: yangi resurs yaratilganda 201 Created + Location header (yangi resurs manzili).
	w.Header().Set("Location", "/books/"+strconv.FormatInt(b.ID, 10)) // FormatInt(42, 10) => "42" (10-lik sanoq)
	writeJSON(w, http.StatusCreated, toResponse(b))
}

// getBook — GET /books/{id}
func (h *Handler) getBook(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r) // ID ni o'qiymiz; xato bo'lsa parseID javobni o'zi yozadi
	if !ok {
		return
	}
	b, err := h.svc.Get(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(b))
}

// updateBook — PUT /books/{id}
func (h *Handler) updateBook(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var req bookRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "")
		return
	}
	b, err := h.svc.Update(r.Context(), id, req.toInput())
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toResponse(b))
}

// deleteBook — DELETE /books/{id}
func (h *Handler) deleteBook(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent) // 204 — muvaffaqiyatli, lekin qaytaradigan tana yo'q
}

// ---------------- Yordamchilar ----------------

// parseID — URL dagi {id} ni musbat int64 ga aylantiradi.
// Ikkita qiymat qaytaradi: id va "muvaffaqiyatlimi" (ok). ok=false bo'lsa javob allaqachon yozilgan.
func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	// ParseInt(s, 10, 64) — s ni 10-lik sanoqdagi, 64 bitga sig'adigan butun son sifatida o'qiydi.
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 { // "abc" yoki "-5" — ikkalasi ham yaroqsiz
		writeError(w, http.StatusBadRequest, "id musbat butun son bo'lishi kerak", "id")
		return 0, false
	}
	return id, true
}

// writeServiceError — service xatosini to'g'ri HTTP status kodiga aylantiradi.
// Bu "xato xaritasi" (error mapping) BITTA joyda — barcha handler'lar bir xil ishlaydi.
func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *domain.ValidationError // errors.As shu o'zgaruvchiga yozadi
	switch {
	case errors.As(err, &vErr): // validatsiya xatosi => 422 Unprocessable Entity
		writeError(w, http.StatusUnprocessableEntity, vErr.Message, vErr.Field)
	case errors.Is(err, domain.ErrNotFound): // topilmadi => 404
		writeError(w, http.StatusNotFound, "kitob topilmadi", "")
	default: // kutilmagan xato => 500. Tafsilotni LOGGA yozamiz, mijozga EMAS (xavfsizlik!)
		h.logger.Error("ichki xato", "method", r.Method, "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "ichki server xatosi", "")
	}
}

// statusRecorder — http.ResponseWriter ni "o'rab", yozilgan status kodni eslab qoladi.
// Embedding: http.ResponseWriter ni nomsiz maydon qilib qo'ysak, uning BARCHA metodlari
// statusRecorder ga "meros" bo'lib o'tadi. Biz faqat WriteHeader ni qayta yozamiz.
type statusRecorder struct {
	http.ResponseWriter     // embedded (ichiga joylangan) interfeys
	status              int // status — yozilgan kod
}

// WriteHeader — status kodni eslab, asl WriteHeader ga uzatadi.
func (s *statusRecorder) WriteHeader(code int) {
	s.status = code                    // eslab qolamiz
	s.ResponseWriter.WriteHeader(code) // asl metodni chaqiramiz
}

// logRequests — middleware: har bir so'rovni metod, yo'l, status va davomiylik bilan loglaydi.
func (h *Handler) logRequests(next http.Handler) http.Handler {
	// http.HandlerFunc(...) — oddiy funksiyani http.Handler interfeysiga aylantiradi (tur o'tkazish).
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()                                              // boshlanish vaqti
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK} // WriteHeader chaqirilmasa — 200 bo'ladi
		next.ServeHTTP(rec, r)                                           // asl handler'ni chaqiramiz
		h.logger.Info("so'rov",
			"method", r.Method, // GET, POST, ...
			"path", r.URL.Path, // /books/1
			"status", rec.status, // 200, 404, ...
			"duration", time.Since(start), // time.Since(t) = time.Now().Sub(t)
		)
	})
}
