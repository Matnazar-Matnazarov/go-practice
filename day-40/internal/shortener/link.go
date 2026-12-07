// Package shortener — loyihaning yuragi: domain (Link) va biznes mantiq (Service).
// Kun 34 dagi Clean Architecture: bu paket HTTP ni ham, saqlash usulini ham BILMAYDI.
package shortener

import (
	"errors" // sentinel xatolar
	"time"   // vaqt
)

// Link — qisqartirilgan havola.
type Link struct {
	Code      string    // Code — qisqa kod: "aZ3kP9q" (URL'da: https://sho.rt/aZ3kP9q)
	URL       string    // URL — asl (uzun) manzil
	CreatedAt time.Time // CreatedAt — yaratilgan vaqt
	ExpiresAt time.Time // ExpiresAt — tugash vaqti. Nol qiymat (time.Time{}) — "hech qachon tugamaydi"
	Clicks    int64     // Clicks — necha marta ochilgan
}

// Expired — havola berilgan vaqtda muddati o'tganmi?
// now ni parametr qilib olamiz — metod sof (pure) bo'ladi va oson test qilinadi.
func (l Link) Expired(now time.Time) bool {
	// IsZero — vaqt nol qiymatmi (ya'ni o'rnatilmaganmi). !now.Before(x) — "now >= x".
	return !l.ExpiresAt.IsZero() && !now.Before(l.ExpiresAt)
}

// Domain xatolari. HTTP qatlami ularni status kodlarga aylantiradi:
//
//	ErrNotFound → 404, ErrExpired → 410 Gone, ErrCodeTaken → 409 Conflict, *ValidationError → 422
var (
	ErrNotFound  = errors.New("havola topilmadi")
	ErrExpired   = errors.New("havola muddati tugagan")
	ErrCodeTaken = errors.New("bu kod band")
)

// ValidationError — kiruvchi ma'lumot xatosi (qaysi maydon va nima uchun).
type ValidationError struct {
	Field   string
	Message string
}

// Error — error interfeysi.
func (e *ValidationError) Error() string { return e.Field + ": " + e.Message }
