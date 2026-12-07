// Bu fayl parollarni XAVFSIZ saqlashni ko'rsatadi.
//
// ❌ HECH QACHON parolni ochiq matnda saqlamang ("12345" bazada).
// ❌ Oddiy SHA-256 ham YETARLI EMAS: u juda tez — hujumchi sekundiga milliardlab parolni sinab ko'radi.
// ✅ Maxsus "sekin" algoritm + tasodifiy "tuz" (salt) ishlatiladi: PBKDF2, bcrypt, scrypt, Argon2.
//
// Biz standart kutubxonadagi crypto/pbkdf2 (Go 1.24+) dan foydalanamiz — tashqi paket kerak emas.
package main

import (
	"crypto/pbkdf2"   // pbkdf2.Key — paroldan kalit (hash) hosil qilish
	"crypto/rand"     // rand.Read — kriptografik xavfsiz tasodifiy baytlar (math/rand EMAS!)
	"crypto/sha256"   // sha256.New — PBKDF2 ichida ishlatiladigan hash funksiya
	"crypto/subtle"   // subtle.ConstantTimeCompare — vaqt bo'yicha xavfsiz solishtirish
	"encoding/base64" // baytlarni matnga aylantirish (bazada saqlash uchun)
	"errors"          // errors.New
	"fmt"             // fmt.Sprintf, fmt.Errorf
	"strconv"         // strconv.Atoi — "600000" => 600000
	"strings"         // strings.Split
)

// Parametrlar. OWASP (xavfsizlik tashkiloti) 2023 tavsiyasi: PBKDF2-HMAC-SHA256 uchun kamida 600 000 iteratsiya.
const (
	DefaultIterations = 600_000 // _ — raqamni o'qish oson bo'lishi uchun ajratuvchi (Go 1.13+)
	saltLen           = 16      // salt uzunligi — 16 bayt (128 bit)
	keyLen            = 32      // hosil bo'ladigan hash uzunligi — 32 bayt (256 bit)
	hashPrefix        = "pbkdf2-sha256"
)

// ErrMalformedHash — saqlangan hash satri buzilgan yoki noma'lum formatda.
var ErrMalformedHash = errors.New("hash formati noto'g'ri")

// PasswordHasher — parol hash'lash sozlamalari.
// Iterations ni maydon qilib qo'ydik: testlarda kichik qiymat beramiz (tezlik uchun),
// production'da esa DefaultIterations.
type PasswordHasher struct {
	Iterations int // nechta marta takrorlab hash'lash. Ko'p => sekin => hujumchiga qimmat
}

// Hash — parolni hash'laydi va "algoritm$iteratsiya$salt$hash" ko'rinishidagi satr qaytaradi.
// Hamma parametr satr ICHIDA saqlanadi — keyinchalik iteratsiyani oshirsak ham, eski hash'lar tekshirilaveradi.
func (h PasswordHasher) Hash(password string) (string, error) {
	salt := make([]byte, saltLen) // 16 baytli bo'sh slice
	// rand.Read — slice'ni kriptografik tasodifiy baytlar bilan to'ldiradi.
	// Salt nima uchun? Ikki foydalanuvchining paroli bir xil ("12345") bo'lsa ham, hash'lari HAR XIL bo'ladi.
	// Shu tufayli hujumchi oldindan hisoblangan jadvallardan ("rainbow table") foydalana olmaydi.
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("salt yaratib bo'lmadi: %w", err)
	}

	// pbkdf2.Key(hash funksiyasi, parol, salt, iteratsiya, natija uzunligi)
	// sha256.New — funksiyaning O'ZI uzatiladi (chaqiruv emas), PBKDF2 uni ichida ko'p marta chaqiradi.
	key, err := pbkdf2.Key(sha256.New, password, salt, h.Iterations, keyLen)
	if err != nil {
		return "", fmt.Errorf("pbkdf2: %w", err)
	}

	// base64.RawStdEncoding — baytlarni matnga aylantiradi, oxiridagi "=" belgilarisiz.
	enc := base64.RawStdEncoding
	return fmt.Sprintf("%s$%d$%s$%s",
		hashPrefix,               // algoritm nomi
		h.Iterations,             // iteratsiyalar soni
		enc.EncodeToString(salt), // salt (matn ko'rinishida)
		enc.EncodeToString(key),  // hash (matn ko'rinishida)
	), nil
}

// VerifyPassword — kiritilgan parol saqlangan hash'ga mosmi?
// Diqqat: bu PasswordHasher'ning metodi EMAS — iteratsiya soni hash satrining o'zidan olinadi.
func VerifyPassword(password, encoded string) (bool, error) {
	// strings.Split — "$" bo'yicha bo'laklarga ajratadi: ["pbkdf2-sha256", "600000", "salt", "hash"].
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != hashPrefix {
		return false, ErrMalformedHash
	}

	iterations, err := strconv.Atoi(parts[1]) // Atoi — "ASCII to integer": matnni songa
	if err != nil || iterations <= 0 {
		return false, ErrMalformedHash
	}

	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[2]) // matndan baytlarga qaytaramiz
	if err != nil {
		return false, ErrMalformedHash
	}
	want, err := enc.DecodeString(parts[3]) // saqlangan hash
	if err != nil || len(want) == 0 {
		return false, ErrMalformedHash
	}

	// Kiritilgan parolni AYNAN shu salt va iteratsiya bilan qayta hash'laymiz.
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	if err != nil {
		return false, fmt.Errorf("pbkdf2: %w", err)
	}

	// subtle.ConstantTimeCompare — ikki slice'ni DOIM bir xil vaqtda solishtiradi.
	// Oddiy bytes.Equal birinchi farq qiladigan baytda to'xtaydi — hujumchi javob vaqtini o'lchab,
	// hash'ni bayt-baytlab "taxmin qilishi" mumkin (timing attack). Constant-time buni oldini oladi.
	// Qaytaradi: 1 — teng, 0 — teng emas.
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
