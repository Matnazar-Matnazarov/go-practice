package shortener

import (
	"context" // har bir amal ctx oladi
	"errors"  // errors.Is
	"fmt"     // fmt.Errorf
	"net/url" // url.Parse — URL ni tekshirish
	"regexp"  // maxsus kod formatini tekshirish
	"strings" // strings.TrimSpace, strings.ToLower
	"time"    // vaqt
)

// Store — Service'ga kerak bo'lgan saqlash imkoniyatlari (interfeys ISHLATUVCHI tomonda — Kun 34).
type Store interface {
	Save(ctx context.Context, l Link) error                 // kod band bo'lsa — ErrCodeTaken
	Get(ctx context.Context, code string) (Link, error)     // topilmasa — ErrNotFound
	IncrementClicks(ctx context.Context, code string) error // bosishlar sonini +1
}

// Cheklovlar.
const (
	maxURLLen   = 2048 // brauzerlar va serverlar odatda shundan uzun URL'larni qo'llab-quvvatlamaydi
	codeLen     = 7    // avtomatik kod uzunligi
	maxAttempts = 5    // to'qnashuvda nechta marta yangi kod yaratib ko'rish
)

// customCodeRe — foydalanuvchi o'zi bergan kod formati: 3-32 belgi, harf/raqam/_/-.
// regexp.MustCompile — dastur boshida bir marta kompilyatsiya qilinadi (xato bo'lsa panic — bu kod xatosi).
var customCodeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)

// reserved — marshrutlar bilan to'qnashadigan kodlar: /api, /healthz, /static.
var reserved = map[string]bool{"api": true, "healthz": true, "static": true}

// Service — biznes mantiq.
type Service struct {
	store   Store
	now     func() time.Time
	newCode func() (string, error)
	maxTTL  time.Duration
}

// Option — "funksional opsiya" (functional options) pattern'i.
// Nima uchun? Konstruktorda ko'p ixtiyoriy parametr bo'lsa: NewService(store, nil, nil, 0, ...) — o'qib bo'lmaydi.
// Opsiyalar bilan: NewService(store, WithClock(f), WithMaxTTL(24*time.Hour)) — aniq va kengaytiriladigan.
type Option func(*Service)

// WithClock — vaqt manbaini almashtiradi (testlar uchun).
func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// WithCodeGenerator — kod generatorini almashtiradi (testlar uchun).
func WithCodeGenerator(gen func() (string, error)) Option {
	return func(s *Service) { s.newCode = gen }
}

// WithMaxTTL — eng uzun ruxsat etilgan muddat.
func WithMaxTTL(d time.Duration) Option {
	return func(s *Service) { s.maxTTL = d }
}

// NewService — standart qiymatlar bilan servis yaratadi, keyin opsiyalarni qo'llaydi.
// opts ...Option — variadic parametr (Kun 2): 0 ta yoki ko'p opsiya berish mumkin.
func NewService(store Store, opts ...Option) *Service {
	s := &Service{
		store:   store,
		now:     time.Now,
		newCode: RandomCode(codeLen),
		maxTTL:  365 * 24 * time.Hour, // 1 yil
	}
	for _, opt := range opts {
		opt(s) // har bir opsiya servisni o'zgartiradi
	}
	return s
}

// ShortenInput — qisqartirish so'rovi.
type ShortenInput struct {
	URL  string        // URL — asl manzil (majburiy)
	Code string        // Code — o'zimiz xohlagan kod (ixtiyoriy)
	TTL  time.Duration // TTL — yashash muddati (0 — cheksiz)
}

// Shorten — yangi qisqa havola yaratadi.
func (s *Service) Shorten(ctx context.Context, in ShortenInput) (Link, error) {
	target, err := normalizeURL(in.URL) // 1. URL ni tekshirish va tozalash
	if err != nil {
		return Link{}, err
	}
	if in.TTL < 0 || in.TTL > s.maxTTL { // 2. muddat chegaralari
		return Link{}, &ValidationError{Field: "ttl", Message: fmt.Sprintf("0 va %s oralig'ida bo'lishi kerak", s.maxTTL)}
	}

	now := s.now().UTC()
	link := Link{URL: target, CreatedAt: now}
	if in.TTL > 0 {
		link.ExpiresAt = now.Add(in.TTL)
	}

	// 3a. Foydalanuvchi o'z kodini bergan bo'lsa — faqat shuni sinaymiz.
	if in.Code != "" {
		if !customCodeRe.MatchString(in.Code) {
			return Link{}, &ValidationError{Field: "code", Message: "3-32 belgi: harf, raqam, '_' yoki '-'"}
		}
		if reserved[strings.ToLower(in.Code)] {
			return Link{}, &ValidationError{Field: "code", Message: "bu kod tizim uchun band qilingan"}
		}
		link.Code = in.Code
		if err := s.store.Save(ctx, link); err != nil {
			return Link{}, fmt.Errorf("shorten %q: %w", in.Code, err)
		}
		return link, nil
	}

	// 3b. Avtomatik kod: to'qnashuv bo'lsa — yangi kod bilan qayta urinamiz.
	for range maxAttempts {
		code, err := s.newCode()
		if err != nil {
			return Link{}, err
		}
		link.Code = code
		err = s.store.Save(ctx, link)
		if err == nil {
			return link, nil // muvaffaqiyat
		}
		if !errors.Is(err, ErrCodeTaken) { // boshqa xato (baza ishlamayapti) — qayta urinish befoyda
			return Link{}, fmt.Errorf("shorten: %w", err)
		}
		// kod band — keyingi aylanishda yangisini sinaymiz
	}
	return Link{}, fmt.Errorf("shorten: %d urinishda noyob kod topilmadi: %w", maxAttempts, ErrCodeTaken)
}

// Resolve — qisqa koddan asl manzilni topadi va bosishlar sonini oshiradi (redirect uchun).
func (s *Service) Resolve(ctx context.Context, code string) (Link, error) {
	link, err := s.store.Get(ctx, code)
	if err != nil {
		return Link{}, fmt.Errorf("resolve %q: %w", code, err)
	}
	if link.Expired(s.now()) {
		return Link{}, fmt.Errorf("resolve %q: %w", code, ErrExpired)
	}
	if err := s.store.IncrementClicks(ctx, code); err != nil {
		return Link{}, fmt.Errorf("resolve %q: %w", code, err)
	}
	link.Clicks++ // qaytariladigan nusxada ham yangilaymiz
	return link, nil
}

// Stats — havola haqida ma'lumot (bosishlar sonini O'ZGARTIRMAYDI).
func (s *Service) Stats(ctx context.Context, code string) (Link, error) {
	link, err := s.store.Get(ctx, code)
	if err != nil {
		return Link{}, fmt.Errorf("stats %q: %w", code, err)
	}
	return link, nil
}

// normalizeURL — URL ni tekshiradi: faqat http/https, host bo'lishi shart, uzunlik chegarasi.
func normalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", &ValidationError{Field: "url", Message: "bo'sh bo'lmasligi kerak"}
	}
	if len(raw) > maxURLLen {
		return "", &ValidationError{Field: "url", Message: "juda uzun"}
	}
	u, err := url.Parse(raw) // url.Parse — matnni qismlarga ajratadi: Scheme, Host, Path, RawQuery...
	if err != nil {
		return "", &ValidationError{Field: "url", Message: "URL formati noto'g'ri"}
	}
	// XAVFSIZLIK: "javascript:alert(1)" yoki "file:///etc/passwd" kabi sxemalarga redirect qilmaymiz!
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", &ValidationError{Field: "url", Message: "faqat http:// yoki https:// manzillar"}
	}
	if u.Host == "" {
		return "", &ValidationError{Field: "url", Message: "host (domen) ko'rsatilmagan"}
	}
	u.Scheme = scheme // "HTTPS://..." => "https://..."
	return u.String(), nil
}
