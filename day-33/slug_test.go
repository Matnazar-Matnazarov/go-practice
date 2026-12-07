// Bu faylda ikki xil test bor:
//  1. Oddiy table-driven test — biz o'ylab topgan misollar.
//  2. FUZZ test — Go o'zi millionlab tasodifiy kirish yasab, xossalarni tekshiradi.
//
// Fuzz testni ishga tushirish:  go test -fuzz=FuzzSlugify -fuzztime=10s
// Oddiy "go test" da fuzz test faqat seed (boshlang'ich) misollar bilan bir marta ishlaydi.
package main

import (
	"strings"      // strings.Contains, HasPrefix, HasSuffix
	"testing"      // testing.T va testing.F
	"unicode/utf8" // utf8.ValidString — fuzzer yaroqsiz UTF-8 ham yuborishi mumkin
)

// TestSlugify — aniq misollar bilan tekshiruv.
func TestSlugify(t *testing.T) {
	tests := []struct {
		in, want string // in — kirish, want — kutilgan natija
	}{
		{"Salom, Dunyo!", "salom-dunyo"},                 // vergul + bo'shliq => bitta '-'
		{"  boshida va oxirida  ", "boshida-va-oxirida"}, // chetdagi bo'shliqlar olib tashlanadi
		{"Go---Lang", "go-lang"},                         // bir nechta '-' => bitta
		{"Kun 33", "kun-33"},                             // raqamlar saqlanadi
		{"", ""},                                         // bo'sh kirish — bo'sh natija
		{"!!!", ""},                                      // faqat belgilar — bo'sh natija
		{"Ўзбекистон 2026", "2026"},                      // kirill harflari lotin emas => tashlab yuboriladi
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) { // subtest nomi sifatida kirishning o'zini ishlatamiz
			if got := Slugify(tc.in); got != tc.want {
				t.Errorf("Slugify(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// FuzzSlugify — FUZZ test. Nomi "Fuzz" bilan boshlanadi va *testing.F qabul qiladi.
//
// Fuzz testda biz "aniq javob" ni emas, "har doim to'g'ri bo'lishi kerak bo'lgan XOSSA" ni tekshiramiz.
// Fuzzer xossani buzadigan kirish topsa — uni testdata/fuzz/FuzzSlugify/ papkasiga saqlaydi,
// va keyingi har bir "go test" da o'sha kirish avtomatik qayta tekshiriladi (regression test).
func FuzzSlugify(f *testing.F) {
	// f.Add — "seed corpus": fuzzer shu misollardan boshlab, ularni o'zgartirib (mutatsiya) yangi kirishlar yasaydi.
	for _, seed := range []string{"Salom, Dunyo!", "  a  b  ", "---", "Ünïcödé 123", "😀go😀"} {
		f.Add(seed)
	}

	// f.Fuzz — har bir tasodifiy kirish uchun chaqiriladigan funksiya.
	// Birinchi parametr doim *testing.T, qolganlari — f.Add dagi turlar bilan bir xil (bu yerda string).
	f.Fuzz(func(t *testing.T, in string) {
		if !utf8.ValidString(in) { // fuzzer "buzuq" baytlar ham yuboradi
			t.Skip("yaroqsiz UTF-8 — bu holatni tekshirmaymiz") // Skip — bu kirishni o'tkazib yuborish
		}

		got := Slugify(in) // test qilinayotgan chaqiruv

		// 1-xossa: faqat a-z, 0-9 va '-'.
		for _, r := range got {
			if !isASCIIAlnum(r) && r != '-' {
				t.Fatalf("Slugify(%q) = %q: ruxsat etilmagan belgi %q", in, got, r)
			}
		}
		// 2-xossa: chetlarida '-' yo'q.
		if strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-") {
			t.Fatalf("Slugify(%q) = %q: '-' bilan boshlanmasligi/tugamasligi kerak", in, got)
		}
		// 3-xossa: "--" yo'q.
		if strings.Contains(got, "--") {
			t.Fatalf("Slugify(%q) = %q: ketma-ket '--' bo'lmasligi kerak", in, got)
		}
		// 4-xossa: idempotentlik — ikkinchi marta qo'llash natijani o'zgartirmaydi.
		if again := Slugify(got); again != got {
			t.Fatalf("idempotent emas: Slugify(%q) = %q, lekin Slugify(%q) = %q", in, got, got, again)
		}
	})
}
