// Bu faylda Slugify funksiyasi bor. Biz uni oddiy testlar BILAN BIRGA
// fuzz test (tasodifiy kirishlar bilan avtomatik test) orqali tekshiramiz.
package main

import (
	"strings" // strings.Builder — matnni samarali yig'ish uchun
	"unicode" // unicode.ToLower — harfni kichik harfga o'tkazish uchun
)

// Slugify — matnni URL uchun xavfsiz "slug" ga aylantiradi.
// Misol: "Salom, Dunyo!"  =>  "salom-dunyo"
//
// Qoidalar (bular "invariant"lar — har doim bajarilishi shart bo'lgan xossalar):
//  1. Natijada faqat a-z, 0-9 va '-' belgilari bo'ladi.
//  2. Natija '-' bilan boshlanmaydi va tugamaydi.
//  3. Ketma-ket ikkita '-' ("--") bo'lmaydi.
//  4. Slugify(Slugify(x)) == Slugify(x)  (idempotentlik: ikki marta qo'llash o'zgartirmaydi).
func Slugify(s string) string {
	var b strings.Builder // b — natijani yig'adigan "quruvchi". Nol qiymati tayyor ishlatishga.
	b.Grow(len(s))        // Grow — oldindan joy ajratamiz, keyin qayta-qayta ajratish bo'lmaydi.

	pendingDash := false // pendingDash — "keyingi harfdan oldin '-' qo'yish kerakmi?" belgisi.

	// for _, r := range s — string bo'ylab RUNE (Unicode belgi) larni aylanib chiqamiz.
	// Diqqat: string bo'yicha range baytlar emas, rune'lar beradi ("ö" = 1 rune, 2 bayt).
	// _ — indeksni ishlatmaymiz, shuning uchun tashlab yuboramiz.
	for _, r := range s {
		r = unicode.ToLower(r) // 'A' => 'a'. Unicode harflarni ham to'g'ri o'giradi.

		// isASCIIAlnum — faqat lotin kichik harf yoki raqam bo'lsa true.
		if isASCIIAlnum(r) {
			// Oldin ajratuvchi uchragan VA natija bo'sh bo'lmasa — '-' qo'yamiz.
			// b.Len() > 0 sharti boshida '-' bo'lishining oldini oladi (2-qoida).
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-') // WriteByte — bitta bayt yozadi ('-' ASCII, 1 bayt)
			}
			pendingDash = false // ajratuvchi "ishlatildi"
			b.WriteRune(r)      // WriteRune — belgini natijaga qo'shamiz
			continue            // continue — tsiklning keyingi aylanishiga o'tamiz
		}

		// Bu yerga kelsak — belgi harf/raqam emas (bo'shliq, vergul, emoji va h.k.).
		// Darhol '-' yozmaymiz, faqat eslab qolamiz. Shu tufayli:
		// ketma-ket bir nechta ajratuvchi faqat BITTA '-' beradi (3-qoida),
		// oxiridagi ajratuvchilar esa umuman '-' bermaydi (2-qoida).
		pendingDash = true
	}

	return b.String() // String() — yig'ilgan natijani string sifatida qaytaradi
}

// isASCIIAlnum — rune 'a'..'z' yoki '0'..'9' oralig'idami?
// rune aslida int32, shuning uchun uni solishtirish (>=, <=) mumkin.
func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') // && — "va", || — "yoki"
}
