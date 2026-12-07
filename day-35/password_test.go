package main

import (
	"errors"
	"strings"
	"testing"
)

// testHasher — testlarda tez ishlashi uchun kam iteratsiya. Mantiq bir xil, faqat tezroq.
var testHasher = PasswordHasher{Iterations: 1000}

func TestHashAndVerify(t *testing.T) {
	hash, err := testHasher.Hash("to'g'ri-parol")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(hash, "pbkdf2-sha256$1000$") { // format to'g'rimi?
		t.Errorf("kutilmagan format: %s", hash)
	}

	ok, err := VerifyPassword("to'g'ri-parol", hash)
	if err != nil || !ok {
		t.Errorf("to'g'ri parol rad etildi: ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("noto'g'ri-parol", hash)
	if err != nil || ok {
		t.Errorf("noto'g'ri parol qabul qilindi: ok=%v err=%v", ok, err)
	}
}

// TestHash_UniqueSalt — bir xil parol ikki marta hash'lansa, natijalar FARQ qilishi kerak.
func TestHash_UniqueSalt(t *testing.T) {
	a, _ := testHasher.Hash("12345678")
	b, _ := testHasher.Hash("12345678")
	if a == b {
		t.Fatal("salt ishlamayapti: bir xil parol bir xil hash berdi")
	}
}

// TestVerify_OldIterationsStillWork — iteratsiya soni hash ichida saqlanadi:
// keyinchalik DefaultIterations oshirilsa ham, eski hash'lar tekshirilaveradi.
func TestVerify_OldIterationsStillWork(t *testing.T) {
	old, _ := PasswordHasher{Iterations: 500}.Hash("parol123")
	if ok, _ := VerifyPassword("parol123", old); !ok {
		t.Fatal("eski iteratsiyali hash tekshirilmadi")
	}
}

func TestVerify_MalformedHash(t *testing.T) {
	cases := []string{
		"",                                // bo'sh
		"oddiy-matn",                      // $ yo'q
		"md5$1000$abc$def",                // noma'lum algoritm
		"pbkdf2-sha256$abc$c2FsdA$aGFzaA", // iteratsiya son emas
		"pbkdf2-sha256$-5$c2FsdA$aGFzaA",  // manfiy iteratsiya
		"pbkdf2-sha256$1000$!!!$aGFzaA",   // salt base64 emas
		"pbkdf2-sha256$1000$c2FsdA$",      // hash bo'sh
	}
	for _, c := range cases {
		if _, err := VerifyPassword("x", c); !errors.Is(err, ErrMalformedHash) {
			t.Errorf("VerifyPassword(%q): ErrMalformedHash kutilgan edi, keldi %v", c, err)
		}
	}
}

// BenchmarkHash — iteratsiya soni tezlikka qanday ta'sir qilishini ko'rish uchun:
//
//	go test -bench=Hash -benchtime=5x
func BenchmarkHash(b *testing.B) {
	h := PasswordHasher{Iterations: DefaultIterations}
	for b.Loop() { // Go 1.24+: b.Loop() — b.N bilan for tsiklining zamonaviy, xavfsizroq ko'rinishi
		_, _ = h.Hash("benchmark-parol")
	}
}
