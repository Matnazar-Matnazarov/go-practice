package shortener_test // "_test" suffiksi — QORA QUTI testi: faqat eksport qilingan API orqali (tashqi foydalanuvchi kabi)

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"day-40/internal/shortener"
	"day-40/internal/store"
)

var t0 = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

// seqCodes — oldindan berilgan kodlarni ketma-ket qaytaradigan generator (to'qnashuvni test qilish uchun).
func seqCodes(codes ...string) func() (string, error) {
	i := 0
	return func() (string, error) {
		c := codes[i%len(codes)]
		i++
		return c, nil
	}
}

// newService — muzlatilgan soat (pointer orqali surish mumkin) bilan servis.
func newService(now *time.Time, opts ...shortener.Option) *shortener.Service {
	all := append([]shortener.Option{shortener.WithClock(func() time.Time { return *now }), shortener.WithMaxTTL(24 * time.Hour)}, opts...)
	return shortener.NewService(store.NewMemory(), all...)
}

func TestShorten_GeneratesCode(t *testing.T) {
	now := t0
	svc := newService(&now)
	link, err := svc.Shorten(context.Background(), shortener.ShortenInput{URL: "  HTTPS://go.dev/doc  "})
	if err != nil {
		t.Fatal(err)
	}
	if len(link.Code) != 7 {
		t.Errorf("kod uzunligi = %d", len(link.Code))
	}
	if link.URL != "https://go.dev/doc" { // bo'shliq olindi, sxema kichik harfga
		t.Errorf("URL = %q", link.URL)
	}
	if !link.CreatedAt.Equal(t0) || !link.ExpiresAt.IsZero() {
		t.Errorf("vaqtlar: %+v", link)
	}
}

func TestShorten_Validation(t *testing.T) {
	now := t0
	svc := newService(&now)
	tests := []struct {
		name  string
		in    shortener.ShortenInput
		field string
	}{
		{"bo'sh url", shortener.ShortenInput{URL: ""}, "url"},
		{"javascript sxema", shortener.ShortenInput{URL: "javascript:alert(1)"}, "url"},
		{"ftp sxema", shortener.ShortenInput{URL: "ftp://files.uz/a"}, "url"},
		{"hostsiz", shortener.ShortenInput{URL: "https:///yol"}, "url"},
		{"juda uzun", shortener.ShortenInput{URL: "https://a.uz/" + strings.Repeat("x", 3000)}, "url"},
		{"manfiy ttl", shortener.ShortenInput{URL: "https://a.uz", TTL: -time.Second}, "ttl"},
		{"juda uzun ttl", shortener.ShortenInput{URL: "https://a.uz", TTL: 48 * time.Hour}, "ttl"},
		{"qisqa kod", shortener.ShortenInput{URL: "https://a.uz", Code: "ab"}, "code"},
		{"yaroqsiz belgi", shortener.ShortenInput{URL: "https://a.uz", Code: "salom dunyo"}, "code"},
		{"band qilingan", shortener.ShortenInput{URL: "https://a.uz", Code: "API"}, "code"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Shorten(context.Background(), tc.in)
			var vErr *shortener.ValidationError
			if !errors.As(err, &vErr) || vErr.Field != tc.field {
				t.Fatalf("%q bo'yicha ValidationError kutilgan edi, keldi: %v", tc.field, err)
			}
		})
	}
}

func TestShorten_CustomCodeTaken(t *testing.T) {
	now := t0
	svc := newService(&now)
	in := shortener.ShortenInput{URL: "https://a.uz", Code: "mening-kodim"}
	if _, err := svc.Shorten(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Shorten(context.Background(), in); !errors.Is(err, shortener.ErrCodeTaken) {
		t.Fatalf("ErrCodeTaken kutilgan edi: %v", err)
	}
}

// TestShorten_RetriesOnCollision — generator avval band kodni beradi, keyin yangisini: servis qayta urinishi kerak.
func TestShorten_RetriesOnCollision(t *testing.T) {
	now := t0
	svc := newService(&now, shortener.WithCodeGenerator(seqCodes("AAAAAAA", "AAAAAAA", "BBBBBBB")))
	first, _ := svc.Shorten(context.Background(), shortener.ShortenInput{URL: "https://a.uz"})
	second, err := svc.Shorten(context.Background(), shortener.ShortenInput{URL: "https://b.uz"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Code != "AAAAAAA" || second.Code != "BBBBBBB" {
		t.Errorf("kodlar: %s, %s", first.Code, second.Code)
	}

	// Generator doim bitta kodni bersa — 5 urinishdan keyin taslim bo'ladi.
	stuck := newService(&now, shortener.WithCodeGenerator(seqCodes("XXXXXXX")))
	_, _ = stuck.Shorten(context.Background(), shortener.ShortenInput{URL: "https://a.uz"})
	if _, err := stuck.Shorten(context.Background(), shortener.ShortenInput{URL: "https://b.uz"}); !errors.Is(err, shortener.ErrCodeTaken) {
		t.Fatalf("ErrCodeTaken kutilgan edi: %v", err)
	}
}

func TestResolve_CountsClicksAndExpires(t *testing.T) {
	now := t0
	svc := newService(&now)
	ctx := context.Background()
	link, _ := svc.Shorten(ctx, shortener.ShortenInput{URL: "https://a.uz", TTL: time.Hour})

	for range 3 {
		if _, err := svc.Resolve(ctx, link.Code); err != nil {
			t.Fatal(err)
		}
	}
	stats, _ := svc.Stats(ctx, link.Code)
	if stats.Clicks != 3 {
		t.Errorf("Clicks = %d, want 3", stats.Clicks)
	}
	if again, _ := svc.Stats(ctx, link.Code); again.Clicks != 3 { // Stats bosishlarni oshirmaydi
		t.Errorf("Stats bosishni oshirib yubordi: %d", again.Clicks)
	}

	now = now.Add(time.Hour) // muddat tugadi
	if _, err := svc.Resolve(ctx, link.Code); !errors.Is(err, shortener.ErrExpired) {
		t.Fatalf("ErrExpired kutilgan edi: %v", err)
	}
	if _, err := svc.Resolve(ctx, "yoq-kod"); !errors.Is(err, shortener.ErrNotFound) {
		t.Fatalf("ErrNotFound kutilgan edi: %v", err)
	}
}

func TestRandomCode(t *testing.T) {
	gen := shortener.RandomCode(10)
	seen := map[string]bool{}
	for range 1000 {
		c, err := gen()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != 10 {
			t.Fatalf("uzunlik: %q", c)
		}
		for _, r := range c {
			if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", r) {
				t.Fatalf("ruxsat etilmagan belgi %q", r)
			}
		}
		seen[c] = true
	}
	if len(seen) != 1000 { // 62^10 variantda 1000 ta kod takrorlanmasligi kerak
		t.Errorf("takroriy kodlar: %d noyob", len(seen))
	}
}
