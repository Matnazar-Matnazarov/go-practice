package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"day-34/internal/domain"
	"day-34/internal/repository"
	"day-34/internal/service"
)

// newTestServer — haqiqiy service + memory repo bilan to'liq router. Log'lar io.Discard ga (ekranni ifloslamaydi).
func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC) } // anonim funksiya — muzlatilgan soat
	svc := service.NewBookService(repository.NewMemoryBookRepository(), now)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil)) // io.Discard — yozilgan hamma narsani "yutib yuboradi"
	return New(svc, logger).Routes()
}

// do — so'rov yuborib, javobni qaytaradigan yordamchi. body bo'sh bo'lsa — tanasiz so'rov.
func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestBooksAPI_FullFlow — API ning "baxtli yo'li" (happy path): yaratish → olish → ro'yxat → yangilash → o'chirish.
func TestBooksAPI_FullFlow(t *testing.T) {
	h := newTestServer(t)

	// 1. POST — yaratish
	rec := do(t, h, http.MethodPost, "/books", `{"title":"O'tkan kunlar","author":"Abdulla Qodiriy","year":1926}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST status = %d, body = %s", rec.Code, rec.Body)
	}
	if loc := rec.Header().Get("Location"); loc != "/books/1" { // Location header to'g'rimi?
		t.Errorf("Location = %q", loc)
	}
	var created bookResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil { // Unmarshal — []byte dan o'qish
		t.Fatal(err)
	}

	// 2. GET — bittasini olish
	rec = do(t, h, http.MethodGet, "/books/1", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "O'tkan kunlar") {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body)
	}

	// 3. GET — ro'yxat (filtr bilan). %20 — URL dagi bo'shliq.
	rec = do(t, h, http.MethodGet, "/books?author=abdulla%20qodiriy", "")
	var list listResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if list.Count != 1 {
		t.Fatalf("Count = %d, want 1", list.Count)
	}

	// 4. PUT — yangilash
	rec = do(t, h, http.MethodPut, "/books/1", `{"title":"Mehrobdan chayon","author":"Abdulla Qodiriy","year":1929}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}

	// 5. DELETE — o'chirish, keyin GET 404 berishi kerak
	if rec = do(t, h, http.MethodDelete, "/books/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: %d", rec.Code)
	}
	if rec = do(t, h, http.MethodGet, "/books/1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("o'chirilgandan keyin GET: %d", rec.Code)
	}
}

// TestBooksAPI_Errors — xato holatlarining barchasi to'g'ri status kod beradimi?
func TestBooksAPI_Errors(t *testing.T) {
	tests := []struct {
		name, method, path, body string
		wantStatus               int
		wantInBody               string // javob tanasida bo'lishi kerak bo'lgan matn
	}{
		{"buzuq JSON", "POST", "/books", `{"title":`, 400, "error"},
		{"noma'lum maydon", "POST", "/books", `{"titel":"x"}`, 400, "unknown field"},
		{"noto'g'ri tur", "POST", "/books", `{"title":"x","author":"y","year":"abc"}`, 400, "year"},
		{"bo'sh tana", "POST", "/books", ``, 400, "bo'sh"},
		{"ikki JSON", "POST", "/books", `{"title":"a"}{"title":"b"}`, 400, "bitta JSON"},
		{"validatsiya", "POST", "/books", `{"title":"","author":"y","year":2000}`, 422, `"field":"title"`},
		{"yaroqsiz id", "GET", "/books/abc", ``, 400, `"field":"id"`},
		{"manfiy id", "GET", "/books/-1", ``, 400, "musbat"},
		{"topilmadi", "GET", "/books/999", ``, 404, "topilmadi"},
		{"ruxsat etilmagan metod", "PATCH", "/books/1", ``, 405, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestServer(t) // har holat uchun toza server
			rec := do(t, h, tc.method, tc.path, tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tc.wantInBody) {
				t.Errorf("body %q ichida %q yo'q", rec.Body.String(), tc.wantInBody)
			}
		})
	}
}

// TestBooksAPI_EmptyListIsArray — bo'sh ro'yxat JSON da null emas, [] bo'lishi kerak.
func TestBooksAPI_EmptyListIsArray(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodGet, "/books", "")
	if !strings.Contains(rec.Body.String(), `"books":[]`) {
		t.Errorf("body = %s", rec.Body)
	}
}

// brokenService — STUB: har doim kutilmagan xato qaytaradi (500 yo'lini tekshirish uchun).
// Interfeysni embedding orqali "bajaramiz": faqat kerakli metodni yozamiz,
// qolganlari chaqirilsa nil interfeys sababli panic bo'ladi (bu testda ular chaqirilmaydi).
type brokenService struct{ BookService }

func (brokenService) List(context.Context, string) ([]domain.Book, error) {
	return nil, errors.New("maxfiy: parol=12345 baza ulanmadi") // bu matn mijozga KO'RINMASLIGI kerak
}

// TestBooksAPI_InternalErrorHidesDetails — 500 da ichki tafsilotlar mijozga oshkor qilinmaydi.
func TestBooksAPI_InternalErrorHidesDetails(t *testing.T) {
	h := New(brokenService{}, slog.New(slog.NewTextHandler(io.Discard, nil))).Routes()
	rec := do(t, h, http.MethodGet, "/books", "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "parol") {
		t.Errorf("ichki xato tafsiloti mijozga chiqib ketdi: %s", rec.Body)
	}
}
