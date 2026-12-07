// Package ratelimit — kalit (IP) bo'yicha TOKEN BUCKET limiter (Kun 31 dagi g'oya, tashqi paketsiz).
//
// Token bucket (tokenlar chelagi):
//   - har bir mijozning "chelagi" bor, unda ko'pi bilan `burst` ta token sig'adi;
//   - chelak sekundiga `rate` ta token bilan to'ladi;
//   - har bir so'rov 1 token "sarflaydi"; token yo'q bo'lsa — so'rov rad etiladi (429).
//
// Natija: qisqa vaqtda `burst` tagacha "portlash" mumkin, uzoq muddatda esa o'rtacha `rate` so'rov/soniya.
package ratelimit

import (
	"sync" // sync.Mutex
	"time" // vaqt
)

// bucket — bitta mijozning chelagi.
type bucket struct {
	tokens float64   // tokens — hozirgi tokenlar (kasr bo'lishi mumkin: 0.5 token)
	last   time.Time // last — oxirgi marta qachon to'ldirilgani
}

// Limiter — ko'p mijozli limiter.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket // kalit (IP) => chelak
	rate    float64            // rate — sekundiga nechta token qo'shiladi
	burst   float64            // burst — chelak sig'imi
	now     func() time.Time   // now — vaqt manbai (testda boshqaramiz)
}

// New — limiter yaratadi.
func New(rate float64, burst int, now func() time.Time) *Limiter {
	return &Limiter{buckets: make(map[string]*bucket), rate: rate, burst: float64(burst), now: now}
}

// Allow — key uchun so'rovga ruxsat bormi? Bor bo'lsa — 1 token sarflanadi.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b, ok := l.buckets[key]
	if !ok { // yangi mijoz — to'la chelak bilan boshlaydi
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}

	// "Dangasa" to'ldirish: har soniyada taymer bilan emas, so'rov kelganda —
	// oxirgi to'ldirishdan beri o'tgan vaqtga qarab tokenlarni qo'shamiz.
	elapsed := now.Sub(b.last).Seconds()             // necha soniya o'tdi (kasr)
	b.tokens = min(l.burst, b.tokens+elapsed*l.rate) // min — chelakdan toshib ketmasin
	b.last = now

	if b.tokens < 1 { // token yetarli emas
		return false
	}
	b.tokens-- // 1 token sarflaymiz
	return true
}

// Len — kuzatilayotgan mijozlar soni.
// ⚠️ Bu oddiy versiyada eski chelaklar hech qachon o'chirilmaydi — millionlab IP bo'lsa xotira o'sadi.
// Production'da: eski (uzoq vaqt ishlatilmagan) chelaklarni vaqti-vaqti bilan tozalash kerak (mashq).
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}
