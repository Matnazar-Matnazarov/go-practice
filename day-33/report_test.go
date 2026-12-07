// GOLDEN FILE testi.
// G'oya: katta matnli natijani kod ichida yozib o'tirmaymiz — uni testdata/*.golden faylida saqlaymiz.
// Test natijani shu fayl bilan solishtiradi.
//
// Format ataylab o'zgartirilsa, golden faylni yangilash:
//
//	go test -run TestRenderReport -update
//
// Keyin "git diff" bilan o'zgarishni ko'zdan kechirib, commit qilinadi.
package main

import (
	"flag"          // flag.Bool — test uchun o'zimizning buyruq qatori bayrog'imiz
	"os"            // os.ReadFile, os.WriteFile
	"path/filepath" // filepath.Join — OS ga mos yo'l yasash ("/" yoki "\")
	"testing"
)

// update — "-update" bayrog'i. Paket darajasida e'lon qilinadi,
// "go test" bayroqlarni o'zi parse qiladi (flag.Parse ni biz chaqirmaymiz).
var update = flag.Bool("update", false, "golden fayllarni joriy natija bilan qayta yozish")

func TestRenderReport(t *testing.T) {
	// Test uchun aniq, o'zgarmas ma'lumot.
	sales := []Sale{
		{Product: "Olma", Qty: 10, Price: 2.5},
		{Product: "Non", Qty: 3, Price: 4},
		{Product: "Sut", Qty: 2, Price: 12.75},
	}
	got := RenderReport("Dekabr hisoboti", sales) // haqiqiy natija

	// testdata — Go uchun MAXSUS papka nomi: go build uni e'tiborsiz qoldiradi,
	// testlar esa joriy papkadan (paket papkasidan) ishga tushadi, shuning uchun nisbiy yo'l ishlaydi.
	golden := filepath.Join("testdata", "report.golden")

	if *update { // *update — pointer orqali bayroq qiymatini o'qiymiz
		// 0o644 — fayl ruxsatlari: egasi o'qiydi/yozadi, boshqalar faqat o'qiydi.
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatalf("golden faylni yozib bo'lmadi: %v", err)
		}
		t.Logf("golden fayl yangilandi: %s", golden) // Logf — faqat -v yoki test yiqilganda ko'rinadi
	}

	want, err := os.ReadFile(golden) // kutilgan natijani fayldan o'qiymiz
	if err != nil {
		t.Fatalf("golden faylni o'qib bo'lmadi (avval -update bilan yarating): %v", err)
	}

	if got != string(want) { // []byte ni string ga o'tkazib solishtiramiz
		// Ikkala matnni ham to'liq chiqaramiz — farqni ko'rish oson bo'lsin.
		t.Errorf("hisobot golden fayldan farq qiladi.\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

// TestRenderReport_Empty — t.TempDir va t.Cleanup ni ko'rsatish uchun kichik test.
func TestRenderReport_Empty(t *testing.T) {
	dir := t.TempDir() // vaqtinchalik papka; test tugagach Go uni O'ZI o'chiradi

	t.Cleanup(func() { // Cleanup — test tugagach (muvaffaqiyatli yoki yo'q) chaqiriladi; defer ga o'xshash
		t.Log("tozalash bajarildi") // real hayotda: bazani yopish, serverni to'xtatish va h.k.
	})

	path := filepath.Join(dir, "empty.txt")                        // vaqtinchalik fayl yo'li
	out := RenderReport("Bo'sh", nil)                              // nil slice — 0 ta sotuv; range nil ustida xavfsiz
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil { // faylga yozib ko'ramiz
		t.Fatal(err)
	}

	data, err := os.ReadFile(path) // qayta o'qiymiz
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != out {
		t.Errorf("yozilgan va o'qilgan matn farq qiladi")
	}
}
