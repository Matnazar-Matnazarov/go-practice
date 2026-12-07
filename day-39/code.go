// Kun 39: Zamonaviy Go — iteratorlar (range-over-func), slices, maps, cmp, min/max/clear.
// Ishga tushirish: go run .        Testlar: go test -v ./...
package main

import (
	"fmt"     // chiqarish
	"maps"    // maps.Collect
	"slices"  // slices.Collect, slices.Values, slices.Backward, slices.Chunk
	"strconv" // strconv.Itoa
	"strings" // strings.NewReader, strings.Lines
)

func main() {
	demoRangeInt()
	demoCustomIterators()
	demoAdapters()
	demoTree()
	demoStdlib()
	demoLines()
	demoBuiltins()
}

// demoRangeInt — Go 1.22+: butun son ustida range.
func demoRangeInt() {
	fmt.Println("=== 1. range over int (Go 1.22+) ===")
	for i := range 3 { // "for i := 0; i < 3; i++" ning qisqa shakli: 0, 1, 2
		fmt.Print(i, " ")
	}
	fmt.Println()
}

// demoCustomIterators — o'zimizning iteratorlar va break.
func demoCustomIterators() {
	fmt.Println("\n=== 2. O'z iteratorimiz: iter.Seq ===")
	fmt.Print("Countdown(5): ")
	for x := range Countdown(5) { // Countdown(5) — func(yield func(int) bool) qaytaradi; Go uni o'zi chaqiradi
		fmt.Print(x, " ")
	}
	fmt.Println()

	fmt.Print("Fibonacci (100 dan kichiklari): ")
	for f := range Fibonacci() { // cheksiz iterator
		if f >= 100 {
			break // break => yield false qaytaradi => Fibonacci ichidagi "return" ishlaydi
		}
		fmt.Print(f, " ")
	}
	fmt.Println()

	// Iterator — oddiy funksiya. Uni for'siz, qo'lda ham chaqirish mumkin (Go aynan shuni qiladi):
	fmt.Print("Qo'lda chaqiruv: ")
	Countdown(3)(func(x int) bool { // iteratorga o'zimiz yield funksiyasini beramiz
		fmt.Print(x, " ")
		return true // true — "davom et"
	})
	fmt.Println()
}

// demoAdapters — Filter/Map/Take zanjiri.
func demoAdapters() {
	fmt.Println("\n=== 3. Adapterlar zanjiri (lazy) ===")
	isEven := func(n int) bool { return n%2 == 0 }
	toLabel := func(n int) string { return "#" + strconv.Itoa(n) }

	// Ichkaridan tashqariga o'qing: Fibonacci → juftlarini qoldir → stringga aylantir → birinchi 6 tasi.
	// Cheksiz ketma-ketlik bo'lsa ham, faqat kerakli qismi hisoblanadi.
	labels := slices.Collect(Take(Map(Filter(Fibonacci(), isEven), toLabel), 6)) // Collect — iterator => slice
	fmt.Println("Juft Fibonacci:", labels)

	for i, v := range Enumerate(slices.Values([]string{"olma", "nok", "uzum"})) { // slices.Values — slice => Seq
		fmt.Printf("  %d: %s\n", i, v)
	}

	names := slices.Values([]string{"Ali", "Vali", "G'ani", "Soli"})
	ages := slices.Values([]int{20, 25, 30}) // qisqaroq — Zip 3 tada to'xtaydi
	for name, age := range Zip(names, ages) {
		fmt.Printf("  %s — %d yosh\n", name, age)
	}
}

// demoTree — daraxtni tartib bilan aylanish.
func demoTree() {
	fmt.Println("\n=== 4. Generic BST + iterator ===")
	var t Tree[string] // nol qiymati — bo'sh, tayyor daraxt
	for _, w := range []string{"mango", "olma", "banan", "anor", "uzum", "olma"} {
		t.Insert(w) // "olma" ikkinchi marta qo'shilmaydi
	}
	fmt.Println("O'sish:  ", slices.Collect(t.All()))
	fmt.Println("Kamayish:", slices.Collect(t.Backward()))

	fmt.Print("'m' dan oldingilari (break bilan): ")
	for w := range t.All() {
		if w >= "m" {
			break // qolgan tugunlarga umuman tegilmaydi
		}
		fmt.Print(w, " ")
	}
	fmt.Println()
}

// demoStdlib — slices, maps, cmp amalda.
func demoStdlib() {
	fmt.Println("\n=== 5. slices / maps / cmp ===")
	text := "Go oddiy. Go tez! Go — ochiq. Oddiy va tez til: Go."
	fmt.Println("TopWords:", TopWords(text, 3))

	prices := map[string]int{"non": 4000, "sut": 12000, "olma": 15000}
	fmt.Println("SortedKeys:", SortedKeys(prices))

	// slices.Backward — slice'ni oxiridan boshiga (indeks bilan).
	fmt.Print("Backward: ")
	for i, v := range slices.Backward([]string{"a", "b", "c"}) {
		fmt.Printf("%d=%s ", i, v)
	}
	fmt.Println()

	// slices.Chunk — slice'ni n tadan bo'laklarga (batch) ajratadi. Masalan bazaga 1000 tadan yozish uchun.
	fmt.Print("Chunk(2): ")
	for chunk := range slices.Chunk([]int{1, 2, 3, 4, 5}, 2) {
		fmt.Print(chunk, " ")
	}
	fmt.Println()

	// maps.Collect — Seq2[K,V] dan map yasaydi. Bu yerda: indeks => meva.
	fruitByIndex := maps.Collect(slices.All([]string{"olma", "nok"})) // slices.All — Seq2[int, E]
	fmt.Println("maps.Collect:", fruitByIndex)

	lo, hi, uniq := Stats([]int{5, 3, 9, 3, 5, 1})
	fmt.Printf("Stats: min=%d max=%d unique=%v\n", lo, hi, uniq)
}

// demoLines — iterator bilan qatorma-qator o'qish.
func demoLines() {
	fmt.Println("\n=== 6. ReadLines: iter.Seq2[Line, error] ===")
	r := strings.NewReader("birinchi qator\nikkinchi qator\nuchinchi qator") // strings.Reader — io.Reader
	for line, err := range ReadLines(r) {
		if err != nil {
			fmt.Println("xato:", err)
			return
		}
		fmt.Printf("  %d: %s\n", line.N, line.Text)
	}

	// strings.Lines (Go 1.24+) — xuddi shunday, lekin string uchun va "\n" saqlanadi.
	n := 0
	for range strings.Lines("a\nb\nc\n") { // qiymat kerak emas — faqat sanaymiz
		n++
	}
	fmt.Println("  strings.Lines qatorlar soni:", n)
}

// demoBuiltins — min, max, clear (Go 1.21+).
func demoBuiltins() {
	fmt.Println("\n=== 7. Builtin: min, max, clear ===")
	fmt.Println("min(3, 1, 2) =", min(3, 1, 2), " max(2.5, 7.1) =", max(2.5, 7.1), ` min("b","a") =`, min("b", "a"))

	m := map[string]int{"a": 1, "b": 2}
	clear(m) // map'dagi HAMMA kalitlarni o'chiradi (map o'zi qoladi, nil bo'lmaydi)
	fmt.Println("clear(map) => len:", len(m))

	s := []int{1, 2, 3}
	clear(s) // slice uchun: elementlarni NOL qiymatga o'rnatadi, uzunlik O'ZGARMAYDI
	fmt.Println("clear(slice) =>", s, "len:", len(s))
}
