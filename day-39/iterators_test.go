package main

import (
	"errors"
	"iter"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/iotest" // iotest.ErrReader — doim xato qaytaradigan Reader
)

func TestCountdown(t *testing.T) {
	if got := slices.Collect(Countdown(4)); !slices.Equal(got, []int{4, 3, 2, 1}) { // slices.Equal — elementma-element solishtirish
		t.Errorf("got %v", got)
	}
	if got := slices.Collect(Countdown(0)); len(got) != 0 {
		t.Errorf("Countdown(0) bo'sh bo'lishi kerak: %v", got)
	}
}

func TestFibonacci_Take(t *testing.T) {
	want := []int{0, 1, 1, 2, 3, 5, 8, 13, 21, 34}
	if got := slices.Collect(Take(Fibonacci(), 10)); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestIteratorsRespectBreak — eng muhim qoida: yield false qaytargach iterator DAVOM ETMASLIGI kerak.
// Agar davom etsa, Go runtime panic qiladi — test shuni ushlaydi.
func TestIteratorsRespectBreak(t *testing.T) {
	var tr Tree[int]
	for _, v := range []int{5, 3, 8, 1, 4, 9} {
		tr.Insert(v)
	}
	seqs := map[string]iter.Seq[int]{
		"Countdown":     Countdown(10),
		"Fibonacci":     Fibonacci(),
		"Filter":        Filter(Fibonacci(), func(int) bool { return true }),
		"Map":           Map(Countdown(10), func(n int) int { return n * 2 }),
		"Take":          Take(Fibonacci(), 100),
		"Tree.All":      tr.All(),
		"Tree.Backward": tr.Backward(),
	}
	for name, seq := range seqs {
		t.Run(name, func(t *testing.T) {
			n := 0
			for range seq {
				n++
				if n == 2 {
					break // yield false — iterator to'xtashi shart
				}
			}
			if n != 2 {
				t.Errorf("n = %d", n)
			}
		})
	}
}

// TestTake_Laziness — Take faqat kerakli miqdorda qiymat so'raydi (ortiqcha hisoblash yo'q).
func TestTake_Laziness(t *testing.T) {
	produced := 0
	counting := func(yield func(int) bool) { // iter.Seq[int] — oddiy funksiya literal sifatida
		for i := 0; ; i++ {
			produced++
			if !yield(i) {
				return
			}
		}
	}
	_ = slices.Collect(Take(counting, 3))
	if produced != 3 {
		t.Errorf("produced = %d, want 3 (Take ortiqcha qiymat so'radi)", produced)
	}
	produced = 0
	_ = slices.Collect(Take(counting, 0))
	if produced != 0 {
		t.Errorf("Take(0) manbani umuman ishga tushirmasligi kerak, produced = %d", produced)
	}
}

func TestMapFilterChain(t *testing.T) {
	odd := func(n int) bool { return n%2 == 1 }
	square := func(n int) int { return n * n }
	got := slices.Collect(Map(Filter(slices.Values([]int{1, 2, 3, 4, 5}), odd), square))
	if !slices.Equal(got, []int{1, 9, 25}) {
		t.Errorf("got %v", got)
	}
}

func TestEnumerateAndZip(t *testing.T) {
	// maps.Collect — Seq2[int, string] => map[int]string
	got := maps.Collect(Enumerate(slices.Values([]string{"a", "b"})))
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("Enumerate: %v", got)
	}

	var pairs []string
	for a, b := range Zip(slices.Values([]string{"x", "y", "z"}), Countdown(2)) { // qisqasi — 2 ta
		pairs = append(pairs, a+strings.Repeat("!", b))
	}
	if !slices.Equal(pairs, []string{"x!!", "y!"}) {
		t.Errorf("Zip: %v", pairs)
	}

	// Zip ichida break — iter.Pull'ning stop() lari ishlashi kerak (aks holda resurs oqadi).
	for range Zip(Fibonacci(), Fibonacci()) {
		break
	}
}

func TestTree(t *testing.T) {
	var tr Tree[int]
	for _, v := range []int{50, 30, 70, 20, 40, 60, 80, 30} {
		tr.Insert(v)
	}
	if tr.Len() != 7 { // 30 takroriy
		t.Errorf("Len = %d, want 7", tr.Len())
	}
	if got := slices.Collect(tr.All()); !slices.IsSorted(got) || len(got) != 7 {
		t.Errorf("All tartiblangan emas: %v", got)
	}
	back := slices.Collect(tr.Backward())
	slices.Reverse(back) // teskarisi o'sish tartibiga teng bo'lishi kerak
	if !slices.Equal(back, slices.Collect(tr.All())) {
		t.Errorf("Backward noto'g'ri: %v", back)
	}

	var empty Tree[string]
	if got := slices.Collect(empty.All()); len(got) != 0 {
		t.Errorf("bo'sh daraxt: %v", got)
	}
}

func TestTopWords(t *testing.T) {
	got := TopWords("Olma nok OLMA, uzum! nok olma anor", 3)
	want := []WordCount{{"olma", 3}, {"nok", 2}, {"anor", 1}} // anor va uzum — 1 tadan, alifbo bo'yicha anor oldin
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := TopWords("bir", 10); len(got) != 1 { // n > so'zlar soni
		t.Errorf("got %v", got)
	}
	if got := TopWords("", 5); len(got) != 0 {
		t.Errorf("bo'sh matn: %v", got)
	}
}

func TestSortedKeys(t *testing.T) {
	if got := SortedKeys(map[int]bool{3: true, 1: false, 2: true}); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("got %v", got)
	}
}

func TestReadLines(t *testing.T) {
	var got []Line
	for line, err := range ReadLines(strings.NewReader("a\nb\n\nc")) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, line)
	}
	want := []Line{{1, "a"}, {2, "b"}, {3, ""}, {4, "c"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestReadLines_Error(t *testing.T) {
	errDisk := errors.New("disk xatosi")
	var gotErr error
	for _, err := range ReadLines(iotest.ErrReader(errDisk)) { // _ — Line kerak emas
		gotErr = err
	}
	if !errors.Is(gotErr, errDisk) {
		t.Fatalf("xato iterator orqali kelishi kerak edi: %v", gotErr)
	}
}

func TestStats(t *testing.T) {
	nums := []int{5, 3, 9, 3}
	lo, hi, uniq := Stats(nums)
	if lo != 3 || hi != 9 || !slices.Equal(uniq, []int{3, 5, 9}) {
		t.Errorf("Stats = %d, %d, %v", lo, hi, uniq)
	}
	if !slices.Equal(nums, []int{5, 3, 9, 3}) { // asl slice o'zgarmasligi kerak (Clone tufayli)
		t.Errorf("asl slice o'zgarib ketdi: %v", nums)
	}
	if lo, hi, uniq := Stats(nil); lo != 0 || hi != 0 || uniq != nil {
		t.Errorf("bo'sh: %d %d %v", lo, hi, uniq)
	}
}

// BenchmarkSliceVsIterator — oraliq slice yaratish va iterator zanjirini solishtirish.
//
//	go test -bench=. -benchmem
func BenchmarkSliceVsIterator(b *testing.B) {
	data := make([]int, 10_000)
	for i := range data {
		data[i] = i
	}
	even := func(n int) bool { return n%2 == 0 }
	double := func(n int) int { return n * 2 }

	b.Run("oraliq-slicelar", func(b *testing.B) {
		for b.Loop() {
			var filtered []int // 1-oraliq slice
			for _, v := range data {
				if even(v) {
					filtered = append(filtered, v)
				}
			}
			mapped := make([]int, 0, len(filtered)) // 2-oraliq slice
			for _, v := range filtered {
				mapped = append(mapped, double(v))
			}
			sum := 0
			for _, v := range mapped {
				sum += v
			}
			_ = sum
		}
	})
	b.Run("iterator-zanjiri", func(b *testing.B) {
		for b.Loop() {
			sum := 0
			for v := range Map(Filter(slices.Values(data), even), double) { // oraliq slice YO'Q
				sum += v
			}
			_ = sum
		}
	})
}
