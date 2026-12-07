// Package config — sozlamalarni yig'adi (Kun 24: flag, Kun 26: environment).
//
// Ustuvorlik (kim kimni bosib ketadi):  buyruq qatori bayrog'i  >  muhit o'zgaruvchisi  >  standart qiymat
//
//	go run .                                  → standart qiymatlar
//	ADDR=:9090 go run .                       → env
//	ADDR=:9090 go run . -addr :7070           → flag yutadi (:7070)
package config

import (
	"errors"  // errors.Join
	"flag"    // flag.FlagSet
	"fmt"     // xato matnlari
	"net/url" // BASE_URL ni tekshirish
	"strconv" // env qiymatlarini songa aylantirish
	"strings" // strings.TrimSuffix
	"time"    // time.ParseDuration
)

// Config — dastur sozlamalari.
type Config struct {
	Addr            string        // Addr — server manzili: ":8080"
	BaseURL         string        // BaseURL — qisqa havolalar uchun asos: "http://localhost:8080"
	RateLimit       float64       // RateLimit — bitta IP uchun sekundiga so'rovlar
	RateBurst       int           // RateBurst — qisqa "portlash" chegarasi
	MaxTTL          time.Duration // MaxTTL — havolaning eng uzun muddati
	ShutdownTimeout time.Duration // ShutdownTimeout — graceful shutdown uchun vaqt
}

// defaults — standart qiymatlar.
func defaults() Config {
	return Config{
		Addr:            ":8080",
		BaseURL:         "http://localhost:8080",
		RateLimit:       5,
		RateBurst:       10,
		MaxTTL:          365 * 24 * time.Hour,
		ShutdownTimeout: 10 * time.Second,
	}
}

// Load — sozlamalarni yig'adi.
//
// args va getenv PARAMETR sifatida keladi (os.Args va os.Getenv to'g'ridan-to'g'ri emas) —
// shuning uchun testda istalgan "muhit" va "bayroqlar" ni berish mumkin, global holat o'zgarmaydi.
func Load(args []string, getenv func(string) string) (Config, error) {
	cfg := defaults()

	// 1-qadam: muhit o'zgaruvchilari standart qiymatlarni bosib ketadi.
	var errs []error // barcha xatolarni yig'amiz — foydalanuvchi hammasini bir martada ko'rsin
	if v := getenv("ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := getenv("BASE_URL"); v != "" {
		cfg.BaseURL = v
	}
	if v := getenv("RATE_LIMIT"); v != "" {
		f, err := strconv.ParseFloat(v, 64) // "5.5" => 5.5
		if err != nil {
			errs = append(errs, fmt.Errorf("RATE_LIMIT: %w", err))
		} else {
			cfg.RateLimit = f // faqat to'g'ri o'qilgan bo'lsa o'zlashtiramiz
		}
	}
	if v := getenv("RATE_BURST"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("RATE_BURST: %w", err))
		} else {
			cfg.RateBurst = n // faqat to'g'ri o'qilgan bo'lsa o'zlashtiramiz
		}
	}
	if v := getenv("MAX_TTL"); v != "" {
		d, err := time.ParseDuration(v) // "720h", "30m", "1h30m"
		if err != nil {
			errs = append(errs, fmt.Errorf("MAX_TTL: %w", err))
		} else {
			cfg.MaxTTL = d // faqat to'g'ri o'qilgan bo'lsa o'zlashtiramiz
		}
	}

	// 2-qadam: bayroqlar. Standart qiymati sifatida HOZIRGI cfg (env qo'llangan) beriladi —
	// bayroq berilmasa, env/standart qiymat qoladi.
	// flag.NewFlagSet — global flag.CommandLine o'rniga alohida to'plam: testda qayta-qayta yaratish mumkin.
	// ContinueOnError — xato bo'lsa os.Exit EMAS, xato qaytaradi.
	fs := flag.NewFlagSet("shortener", flag.ContinueOnError)
	fs.StringVar(&cfg.Addr, "addr", cfg.Addr, "server manzili (env: ADDR)")
	fs.StringVar(&cfg.BaseURL, "base-url", cfg.BaseURL, "qisqa havolalar asosi (env: BASE_URL)")
	fs.Float64Var(&cfg.RateLimit, "rate", cfg.RateLimit, "IP uchun so'rov/soniya (env: RATE_LIMIT)")
	fs.IntVar(&cfg.RateBurst, "burst", cfg.RateBurst, "burst chegarasi (env: RATE_BURST)")
	fs.DurationVar(&cfg.MaxTTL, "max-ttl", cfg.MaxTTL, "eng uzun TTL (env: MAX_TTL)")
	fs.DurationVar(&cfg.ShutdownTimeout, "shutdown-timeout", cfg.ShutdownTimeout, "graceful shutdown vaqti")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	// 3-qadam: tekshiruv (validation).
	cfg.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/") // "http://x/" => "http://x" (keyin "/"+code qo'shamiz)
	if u, err := url.Parse(cfg.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("BASE_URL noto'g'ri: %q", cfg.BaseURL))
	}
	if cfg.RateLimit <= 0 {
		errs = append(errs, errors.New("rate musbat bo'lishi kerak"))
	}
	if cfg.RateBurst < 1 {
		errs = append(errs, errors.New("burst kamida 1 bo'lishi kerak"))
	}
	if cfg.MaxTTL <= 0 {
		errs = append(errs, errors.New("max-ttl musbat bo'lishi kerak"))
	}

	// errors.Join (Go 1.20+) — bir nechta xatoni bittaga birlashtiradi. errs bo'sh bo'lsa — nil qaytaradi.
	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
