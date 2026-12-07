// Bu faylda shablonlarda ishlatiladigan O'ZIMIZNING funksiyalarimiz (FuncMap) bor.
// Shablon tili ataylab sodda: unda "a + b" yoki "narxni formatlash" yo'q.
// Bunday ishlarni Go funksiyasi sifatida yozib, shablonga "ro'yxatdan o'tkazamiz".
package main

import (
	"strconv" // strconv.Itoa — son => matn
	"strings" // strings.ToUpper, strings.Builder
	"time"    // time.Time.Format
)

// funcMap — shablonda ishlatiladigan nom => Go funksiya.
// Turi map[string]any: html/template.FuncMap va text/template.FuncMap ikkalasi ham shu turdagi map.
// Funksiya 1 ta qiymat yoki (qiymat, error) qaytarishi mumkin. error qaytsa — shablon bajarilishi to'xtaydi.
var funcMap = map[string]any{
	"upper": strings.ToUpper,                     // {{.Author | upper}} => "ABDULLA QODIRIY". Tayyor funksiyani to'g'ridan-to'g'ri beramiz
	"add":   func(a, b int) int { return a + b }, // {{add $i 1}} — anonim funksiya
	"som":   formatSom,                           // {{som .Price}} => "125 000 so'm"
	"date":  formatDate,                          // {{date .Published}} => "07.12.2026"
}

// formatSom — butun sonni ming bo'luvchilari bilan "so'm" formatiga keltiradi: 1250000 => "1 250 000 so'm".
func formatSom(amount int) string {
	s := strconv.Itoa(amount) // 1250000 => "1250000"
	neg := false              // manfiy sonmi?
	if amount < 0 {
		neg = true
		s = s[1:] // "-" belgisini olib tashlaymiz: s[1:] — 1-indeksdan oxirigacha
	}

	var b strings.Builder
	// Chapdan o'ngga yuramiz. Har bir raqamdan oldin: agar o'ng tomonda qolgan raqamlar soni 3 ga karrali bo'lsa
	// (va bu birinchi raqam bo'lmasa) — bo'shliq qo'yamiz.
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 { // % — bo'linmaning qoldig'i
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}

	if neg {
		return "-" + b.String() + " so'm"
	}
	return b.String() + " so'm"
}

// formatDate — sanani o'zbekcha odatiy ko'rinishga keltiradi: 07.12.2026
//
// Go'da sana formati G'ALATI, lekin mantiqiy: "namuna sana" yoziladi.
// Namuna sana — Mon Jan 2 15:04:05 MST 2006 (ya'ni 01/02 03:04:05PM '06 -0700 — 1,2,3,4,5,6,7).
//
//	"02"   — kun (2 xonali)       "01" — oy (2 xonali)
//	"2006" — yil (4 xonali)       "15" — soat (24 soatlik)
//	"04"   — daqiqa               "05" — soniya
//
// "YYYY-MM-DD" kabi harflar Go'da ISHLAMAYDI!
func formatDate(t time.Time) string {
	return t.Format("02.01.2006")
}
