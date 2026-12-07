package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"day-40/internal/shortener"
	"day-40/internal/store"
)

// allowAll / denyAll — rate limiter stub'lari.
type allowAll struct{}

func (allowAll) Allow(string) bool { return true }

type denyAll struct{}

func (denyAll) Allow(string) bool { return false }

// testServer — muzlatilgan soat (pointer — surish mumkin) bilan to'liq router.
func testServer(t *testing.T, now *time.Time, limiter Allower) http.Handler {
	t.Helper()
	svc := shortener.NewService(store.NewMemory(), shortener.WithClock(func() time.Time { return *now }))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(svc, "https://sho.rt", logger).Routes(limiter)
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestFullFlow(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	h := testServer(t, &now, allowAll{})

	// 1. Yaratish
	rec := do(h, "POST", "/api/links", `{"url":"https://go.dev","code":"godev","ttl_seconds":60}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST: %d %s", rec.Code, rec.Body)
	}
	var created linkResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ShortURL != "https://sho.rt/godev" || created.ExpiresAt == nil {
		t.Errorf("javob: %+v", created)
	}
	if rec.Header().Get("Location") != "/api/links/godev" {
		t.Errorf("Location = %q", rec.Header().Get("Location"))
	}

	// 2. Redirect (2 marta)
	for range 2 {
		rec = do(h, "GET", "/godev", "")
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://go.dev" {
			t.Fatalf("redirect: %d %q", rec.Code, rec.Header().Get("Location"))
		}
	}

	// 3. Statistika
	rec = do(h, "GET", "/api/links/godev", "")
	var stats linkResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &stats)
	if stats.Clicks != 2 {
		t.Errorf("Clicks = %d, want 2", stats.Clicks)
	}

	// 4. Muddat tugadi => 410 Gone
	now = now.Add(time.Minute)
	if rec = do(h, "GET", "/godev", ""); rec.Code != http.StatusGone {
		t.Fatalf("muddati o'tgan: %d", rec.Code)
	}
}

func TestErrors(t *testing.T) {
	now := time.Now()
	h := testServer(t, &now, allowAll{})
	do(h, "POST", "/api/links", `{"url":"https://a.uz","code":"band"}`)

	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"buzuq JSON", "POST", "/api/links", `{`, 400},
		{"noma'lum maydon", "POST", "/api/links", `{"link":"https://a.uz"}`, 400},
		{"yaroqsiz URL", "POST", "/api/links", `{"url":"javascript:alert(1)"}`, 422},
		{"band kod", "POST", "/api/links", `{"url":"https://b.uz","code":"band"}`, 409},
		{"yo'q kod — redirect", "GET", "/yoqkod", "", 404},
		{"yo'q kod — stats", "GET", "/api/links/yoqkod", "", 404},
		{"noto'g'ri metod", "DELETE", "/api/links", "", 405},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if rec := do(h, tc.method, tc.path, tc.body); rec.Code != tc.want {
				t.Errorf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestRateLimit_OnlyOnCreate(t *testing.T) {
	now := time.Now()
	h := testServer(t, &now, denyAll{})

	rec := do(h, "POST", "/api/links", `{"url":"https://a.uz"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("429 + Retry-After kutilgan edi: %d", rec.Code)
	}
	if rec := do(h, "GET", "/healthz", ""); rec.Code != http.StatusOK { // GET'lar cheklanmagan
		t.Fatalf("healthz: %d", rec.Code)
	}
}

func TestIndexAndHealth(t *testing.T) {
	now := time.Now()
	h := testServer(t, &now, allowAll{})
	rec := do(h, "GET", "/", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Qisqa havola") {
		t.Fatalf("index: %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
}

func TestRequestID(t *testing.T) {
	now := time.Now()
	h := testServer(t, &now, allowAll{})

	rec := do(h, "GET", "/healthz", "")
	if id := rec.Header().Get("X-Request-ID"); len(id) != 12 {
		t.Errorf("yaratilgan ID: %q", id)
	}

	req := httptest.NewRequest("GET", "/healthz", nil)
	req.Header.Set("X-Request-ID", "proksidan-kelgan")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Request-ID") != "proksidan-kelgan" { // mavjud ID saqlanadi
		t.Errorf("ID = %q", rec.Header().Get("X-Request-ID"))
	}
}

// panicService — Resolve da panic qiladigan stub.
type panicService struct{ Service }

func (panicService) Resolve(context.Context, string) (shortener.Link, error) {
	panic("kutilmagan xato")
}

func TestRecoverer(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := New(panicService{}, "https://sho.rt", logger).Routes(allowAll{})

	rec := do(h, "GET", "/abc", "") // panic bo'ladi — lekin test (va server) yiqilmasligi kerak
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}
