// Bu fayl standart kutubxonadagi zamonaviy paketlar va iteratorlarni amaliy misolda ko'rsatadi:
//
//	slices — slice'lar bilan ishlash (Go 1.21+), iterator funksiyalari (Go 1.23+)
//	maps   — map'lar bilan ishlash (Go 1.21+), iterator funksiyalari (Go 1.23+)
//	cmp    — solishtirish: cmp.Compare, cmp.Or (Go 1.22+)
//	strings.FieldsSeq, strings.Lines — iterator qaytaradigan string funksiyalari (Go 1.24+)
//	min, max, clear — builtin funksiyalar (Go 1.21+)
package main

import (
	"bufio"   // bufio.Scanner — oqimni qatorma-qator o'qish
	"cmp"     // cmp.Compare, cmp.Or
	"io"      // io.Reader
	"iter"    // iter.Seq2
	"maps"    // maps.Keys, maps.All
	"slices"  // slices.SortFunc, slices.Sorted, slices.Collect
	"strings" // strings.FieldsSeq, strings.ToLower, strings.Trim
	"unicode" // unicode.IsLetter
)

// WordCount — so'z va uning necha marta uchragani.
type WordCount struct {
	Word  string
	Count int
}

// TopWords — matndagi eng ko'p uchragan n ta so'z.
// Tartib: avval soni bo'yicha KAMAYISH, soni teng bo'lsa — alifbo bo'yicha O'SISH.
func TopWords(text string, n int) []WordCount {
	counts := make(map[string]int) // so'z => soni

	// strings.FieldsSeq — bo'shliqlar bo'yicha bo'ladi va ITERATOR qaytaradi.
	// strings.Fields dan farqi: oraliq []string slice YARATILMAYDI — katta matnlarda xotira tejaladi.
	for w := range strings.FieldsSeq(text) {
		// TrimFunc — boshidagi va oxiridagi harf bo'lmagan belgilarni olib tashlaydi: "dunyo!" => "dunyo".
		w = strings.ToLower(strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }))
		if w != "" {
			counts[w]++ // map'da yo'q kalit uchun nol qiymat (0) qaytadi, shuning uchun ++ xavfsiz
		}
	}

	// maps.All(counts) — map'ni Seq2[kalit, qiymat] iteratoriga aylantiradi.
	result := make([]WordCount, 0, len(counts))
	for w, c := range maps.All(counts) { // oddiy "for w, c := range counts" bilan bir xil — iteratorni ko'rsatish uchun
		result = append(result, WordCount{Word: w, Count: c})
	}

	// Ko'p kalitli tartiblash. cmp.Or — birinchi NOL BO'LMAGAN qiymatni qaytaradi:
	//   soni bo'yicha solishtirish 0 (teng) bo'lsa — so'z bo'yicha solishtirishga o'tadi.
	slices.SortFunc(result, func(a, b WordCount) int {
		return cmp.Or(
			cmp.Compare(b.Count, a.Count), // b, a — TESKARI tartib (kamayish)
			cmp.Compare(a.Word, b.Word),   // a, b — o'sish (alifbo)
		)
	})

	// min — builtin (Go 1.21+): n ko'p bo'lsa ham slice chegarasidan chiqmaymiz.
	return result[:min(n, len(result))]
}

// SortedKeys — map kalitlarini tartiblangan holda qaytaradi.
// [K cmp.Ordered, V any] — kalit tartiblanadigan, qiymat istalgan tur.
func SortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	// maps.Keys(m) — kalitlar iteratori (iter.Seq[K]), slices.Sorted — iteratorni yig'ib, tartiblab, slice qaytaradi.
	// Go 1.23 dan oldin: keys := make([]K, 0, len(m)); for k := range m { keys = append(keys, k) }; sort...
	return slices.Sorted(maps.Keys(m))
}

// Line — fayldagi bitta qator: raqami va matni.
type Line struct {
	N    int    // N — qator raqami (1 dan)
	Text string // Text — qator matni
}

// ReadLines — io.Reader dan qatorlarni ITERATOR sifatida beradi. Xato ham iterator orqali keladi.
//
// iter.Seq2[Line, error] — "qiymat + xato" juftligi. Odatiy ishlatish:
//
//	for line, err := range ReadLines(f) {
//	    if err != nil { return err }
//	    ...
//	}
//
// Foydasi: 10 GB faylni ham xotiraga to'liq yuklamasdan, qatorma-qator qayta ishlash mumkin.
func ReadLines(r io.Reader) iter.Seq2[Line, error] {
	return func(yield func(Line, error) bool) {
		sc := bufio.NewScanner(r) // Scanner — standart holda qatorlar bo'yicha o'qiydi
		n := 0
		for sc.Scan() { // Scan — keyingi qatorni o'qiydi; oxiriga yetsa yoki xato bo'lsa false
			n++
			if !yield(Line{N: n, Text: sc.Text()}, nil) {
				return
			}
		}
		if err := sc.Err(); err != nil { // tsikl xato tufayli to'xtagan bo'lsa — xatoni ham uzatamiz
			yield(Line{}, err)
		}
	}
}

// Stats — sonlar haqida qisqa statistika: min, max va takrorlanmaydigan qiymatlar.
func Stats(nums []int) (lo, hi int, unique []int) {
	if len(nums) == 0 {
		return 0, 0, nil
	}
	// slices.Min / slices.Max — slice'dagi eng kichik/katta (bo'sh slice'da PANIC — shuning uchun yuqorida tekshirdik).
	lo, hi = slices.Min(nums), slices.Max(nums)

	// slices.Clone — nusxa: asl slice'ni o'zgartirmaslik uchun (Sort joyida — in-place ishlaydi!).
	sorted := slices.Clone(nums)
	slices.Sort(sorted)
	// slices.Compact — KETMA-KET takrorlarni olib tashlaydi (shuning uchun avval tartiblaymiz).
	unique = slices.Compact(sorted)
	return lo, hi, unique
}
