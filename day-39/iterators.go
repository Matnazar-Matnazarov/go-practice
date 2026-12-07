// Bu fayl Go 1.23+ ITERATORLARINI (range-over-func) noldan tushuntiradi.
//
// Iterator nima? — "ketma-ket qiymatlar beradigan narsa". Slice, map, kanal — bular tayyor iteratorlar
// (ular ustida "for range" ishlaydi). Go 1.23 dan boshlab O'ZIMIZNING funksiyalarimiz ustida ham
// "for range" ishlatish mumkin.
//
// Asosiy turlar (iter paketida):
//
//	type Seq[V any]     func(yield func(V) bool)       // bitta qiymat:   for v := range seq
//	type Seq2[K, V any] func(yield func(K, V) bool)    // ikki qiymat:   for k, v := range seq2
//
// "yield" — "ber, uzat" degani. Iterator har bir qiymatni yield(v) orqali for tsikli tanasiga BERADI.
// yield false qaytarsa — tsikl "break" qilingan, iterator DARHOL to'xtashi SHART.
package main

import (
	"iter" // iter.Seq, iter.Seq2, iter.Pull
)

// Countdown — n dan 1 gacha sanaydigan iterator.
// Ishlatish: for x := range Countdown(3) { ... }  =>  3, 2, 1
func Countdown(n int) iter.Seq[int] {
	// Iterator — bu FUNKSIYA qaytaradigan funksiya. Tashqi funksiya parametrlarni oladi,
	// ichki funksiya (closure) esa for tsikli tomonidan chaqiriladi.
	return func(yield func(int) bool) {
		for i := n; i >= 1; i-- {
			if !yield(i) { // qiymatni tsikl tanasiga beramiz; false — tsikl break qildi
				return // DARHOL chiqamiz. Aks holda Go PANIC qiladi: "range function continued iteration after function for loop body returned false"
			}
		}
	}
}

// Fibonacci — CHEKSIZ iterator: 0, 1, 1, 2, 3, 5, 8, ...
// Cheksiz bo'lsa ham xavfsiz: iterator "dangasa" (lazy) — qiymat faqat SO'RALGANDA hisoblanadi.
// Chaqiruvchi break qilganda (yoki Take ishlatganda) to'xtaydi.
func Fibonacci() iter.Seq[int] {
	return func(yield func(int) bool) {
		a, b := 0, 1 // bir qatorda ikki o'zgaruvchi
		for {        // shartsiz for — cheksiz tsikl
			if !yield(a) {
				return
			}
			a, b = b, a+b // parallel o'zlashtirish: o'ng tomon AVVAL to'liq hisoblanadi, keyin yoziladi
		}
	}
}

// ---------------- Generic adapterlar ----------------
// Bular iteratorni OLIB, yangi iterator QAYTARADI. Zanjir qilib ulash mumkin:
//   Take(Filter(Fibonacci(), isEven), 5)
// Hech qanday oraliq slice yaratilmaydi — har bir qiymat zanjir bo'ylab bittadan "oqib" o'tadi.

// Filter — faqat shart bajarilgan qiymatlarni o'tkazadi.
// [V any] — type parameter (Kun 12): istalgan tur bilan ishlaydi.
func Filter[V any](seq iter.Seq[V], keep func(V) bool) iter.Seq[V] {
	return func(yield func(V) bool) {
		for v := range seq { // ichki iterator ustida range — u ham range-over-func!
			if keep(v) && !yield(v) { // shart bajarilsa — uzatamiz; yield false bo'lsa — to'xtaymiz
				return
			}
		}
	}
}

// Map — har bir qiymatni boshqa qiymatga (ehtimol boshqa TURga) aylantiradi.
// [In, Out any] — ikkita type parameter: masalan int => string.
func Map[In, Out any](seq iter.Seq[In], f func(In) Out) iter.Seq[Out] {
	return func(yield func(Out) bool) {
		for v := range seq {
			if !yield(f(v)) {
				return
			}
		}
	}
}

// Take — faqat birinchi n ta qiymat. Cheksiz iteratorni "kesish" uchun.
func Take[V any](seq iter.Seq[V], n int) iter.Seq[V] {
	return func(yield func(V) bool) {
		if n <= 0 { // 0 ta kerak bo'lsa — ichki iteratorni umuman ishga tushirmaymiz
			return
		}
		count := 0
		for v := range seq {
			if !yield(v) {
				return
			}
			count++
			if count == n { // yetarli — return qilamiz; bu ichki "for range seq" ni ham to'xtatadi
				return
			}
		}
	}
}

// Enumerate — Seq[V] ni Seq2[int, V] ga aylantiradi: (0, a), (1, b), ...
func Enumerate[V any](seq iter.Seq[V]) iter.Seq2[int, V] {
	return func(yield func(int, V) bool) {
		i := 0
		for v := range seq {
			if !yield(i, v) { // Seq2 — yield IKKI qiymat oladi
				return
			}
			i++
		}
	}
}

// Zip — ikki iteratorni juftlab yuradi: (a1,b1), (a2,b2), ... qisqasi tugaganda to'xtaydi.
//
// Muammo: "for range" bir vaqtda faqat BITTA iterator ustida yuradi. Ikkitasini parallel yurish uchun
// iter.Pull kerak: u "push" iteratorni "pull" (tortib olinadigan) ko'rinishga o'tkazadi:
//
//	next, stop := iter.Pull(seq)
//	v, ok := next() // keyingi qiymatni o'zimiz so'raymiz; ok=false — tugadi
//	stop()          // ishimiz bitgach — SHART! Aks holda ichki goroutine'ga o'xshash resurs oqib ketadi
func Zip[A, B any](as iter.Seq[A], bs iter.Seq[B]) iter.Seq2[A, B] {
	return func(yield func(A, B) bool) {
		nextA, stopA := iter.Pull(as)
		defer stopA() // funksiya qanday tugamasin — to'xtatamiz
		nextB, stopB := iter.Pull(bs)
		defer stopB()

		for {
			a, okA := nextA()
			b, okB := nextB()
			if !okA || !okB { // biri tugadi
				return
			}
			if !yield(a, b) {
				return
			}
		}
	}
}
