// Package domain — loyihaning "yuragi": biznes tushunchalari (entity) va qoidalari.
//
// Clean Architecture qoidasi: domain HECH NARSAGA bog'liq emas.
// Bu yerda net/http, database/sql, encoding/json YO'Q. Faqat sof Go.
// Shuning uchun domain'ni istalgan joyda (HTTP, CLI, gRPC, test) qayta ishlatish mumkin.
package domain // paket nomi = papka nomi (odatiy qoida)

import (
	"errors"       // errors.New — sentinel xatolar uchun
	"strings"      // strings.TrimSpace — bo'shliqlarni olib tashlash uchun
	"time"         // time.Time — yaratilgan vaqt uchun
	"unicode/utf8" // utf8.RuneCountInString — harflar sonini (baytlar emas!) sanash uchun
)

// Book — kitob. Bu "entity" (mohiyat): o'zining ID si bor va vaqt o'tishi bilan o'zgarishi mumkin.
// E'tibor bering: `json:"..."` teglari YO'Q. JSON — bu HTTP qatlamining ishi, domain'niki emas.
type Book struct {
	ID        int64     // ID — noyob identifikator (repository beradi)
	Title     string    // Title — kitob nomi
	Author    string    // Author — muallif
	Year      int       // Year — nashr yili
	CreatedAt time.Time // CreatedAt — tizimga qo'shilgan vaqt
}

// Domain qoidalari uchun konstantalar. Raqamlarni kod ichida "sehrli son" qilib yozmaymiz.
const (
	MaxTitleLen = 200  // MaxTitleLen — nomning maksimal uzunligi (harflarda)
	MinYear     = 1450 // MinYear — Gutenberg bosmaxonasidan oldingi kitoblarni qabul qilmaymiz :)
	MaxYear     = 2100 // MaxYear — kelajakdan kelgan kitoblarni ham :)
)

// ErrNotFound — "so'ralgan narsa topilmadi" degan umumiy xato.
// Repository uni qaytaradi, HTTP qatlami esa uni 404 ga aylantiradi.
// Domain'da e'lon qilinadi — shunda HAMMA qatlamlar bir xil xatoni biladi.
var ErrNotFound = errors.New("topilmadi")

// ValidationError — kiruvchi ma'lumot qoidaga mos kelmasa qaytariladigan xato TURI.
// Oddiy errors.New dan farqi: ichida qo'shimcha ma'lumot (qaysi maydon) bor.
type ValidationError struct {
	Field   string // Field — qaysi maydon xato ("title", "year", ...)
	Message string // Message — nima xato ekanligi
}

// Error — error interfeysini bajarish uchun shart bo'lgan yagona metod.
// Pointer receiver (*ValidationError): biz doim &ValidationError{...} qaytaramiz.
func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message // masalan: "title: bo'sh bo'lmasligi kerak"
}

// Validate — kitob domain qoidalariga mosmi? Mos bo'lsa nil qaytaradi.
// Qiymat receiver (b Book): metod kitobni o'zgartirmaydi, faqat o'qiydi.
func (b Book) Validate() error {
	// strings.TrimSpace — boshidagi va oxiridagi bo'shliqlarni olib tashlaydi: "  abc " => "abc".
	if strings.TrimSpace(b.Title) == "" {
		return &ValidationError{Field: "title", Message: "bo'sh bo'lmasligi kerak"}
	}
	// len(s) BAYTLAR sonini beradi ("ö" = 2 bayt). Harflar soni uchun utf8.RuneCountInString.
	if utf8.RuneCountInString(b.Title) > MaxTitleLen {
		return &ValidationError{Field: "title", Message: "200 belgidan oshmasligi kerak"}
	}
	if strings.TrimSpace(b.Author) == "" {
		return &ValidationError{Field: "author", Message: "bo'sh bo'lmasligi kerak"}
	}
	if b.Year < MinYear || b.Year > MaxYear { // || — "yoki": ikkala chegaradan biri buzilsa
		return &ValidationError{Field: "year", Message: "1450 va 2100 oralig'ida bo'lishi kerak"}
	}
	return nil // hamma qoida bajarildi
}
