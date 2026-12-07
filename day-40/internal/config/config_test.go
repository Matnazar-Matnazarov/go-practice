package config

import (
	"strings"
	"testing"
	"time"
)

// env — map'dan getenv funksiyasini yasaydi. Haqiqiy muhit o'zgaruvchilariga tegmaymiz.
func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] } // yo'q kalit — "" (nol qiymat)
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := Load(nil, env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg != defaults() { // struct'larni == bilan solishtirish (hamma maydonlar solishtiriladigan)
		t.Errorf("got %+v", cfg)
	}
}

func TestLoad_Priority(t *testing.T) {
	cfg, err := Load(
		[]string{"-addr", ":7070"}, // flag
		env(map[string]string{"ADDR": ":9090", "RATE_LIMIT": "2.5", "MAX_TTL": "720h", "BASE_URL": "https://sho.rt/"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":7070" { // flag env'ni bosib ketadi
		t.Errorf("Addr = %q, want :7070", cfg.Addr)
	}
	if cfg.RateLimit != 2.5 || cfg.MaxTTL != 720*time.Hour { // env standartni bosib ketadi
		t.Errorf("env qo'llanmadi: %+v", cfg)
	}
	if cfg.BaseURL != "https://sho.rt" { // oxiridagi "/" olib tashlandi
		t.Errorf("BaseURL = %q", cfg.BaseURL)
	}
}

func TestLoad_Errors(t *testing.T) {
	_, err := Load(nil, env(map[string]string{
		"RATE_LIMIT": "tez",    // son emas
		"RATE_BURST": "0",      // < 1
		"MAX_TTL":    "1 kun",  // duration emas
		"BASE_URL":   "sho.rt", // sxema yo'q
	}))
	if err == nil {
		t.Fatal("xato kutilgan edi")
	}
	// errors.Join — barcha xatolar bitta xabarda (har biri yangi qatorda).
	for _, want := range []string{"RATE_LIMIT", "burst", "MAX_TTL", "BASE_URL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("xato matnida %q yo'q:\n%v", want, err)
		}
	}
}

func TestLoad_UnknownFlag(t *testing.T) {
	if _, err := Load([]string{"-nomalum"}, env(nil)); err == nil {
		t.Fatal("noma'lum bayroq xato berishi kerak")
	}
}
