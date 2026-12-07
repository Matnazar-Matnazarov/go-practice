// Kun 33: Kengaytirilgan Testing — Mock, Stub, Fake, Fuzz, Golden fayllar, httptest.
// Bu fayl faqat demo: asosiy o'rganish *_test.go fayllarida.
// Ishga tushirish: go run .        Testlar: go test -v ./...
package main // main paketi — bajariladigan dastur

import (
	"errors"            // errors.Is — xato turini tekshirish uchun
	"fmt"               // ekranga chiqarish uchun
	"io"                // io.ReadAll — javob tanasini to'liq o'qish uchun
	"net/http"          // http.Get — HTTP so'rov yuborish uchun
	"net/http/httptest" // httptest.NewServer — vaqtinchalik test server
)

func main() {
	// ===== 1. Dependency Injection: servisga yuboruvchi va soatni tashqaridan beramiz =====
	fmt.Println("=== 1. WelcomeService (Dependency Injection) ===")
	svc := NewWelcomeService(ConsoleSender{}, realClock{}) // real ishda bu yerda SMTP yuboruvchi bo'lardi

	// To'g'ri email bilan chaqiramiz — xat "yuboriladi" (ekranga chiqadi).
	if err := svc.Welcome(User{Name: "Ali", Email: "ali@example.com"}); err != nil {
		fmt.Println("xato:", err) // bu qator ishlamasligi kerak
	}

	// Noto'g'ri email — xato qaytadi.
	err := svc.Welcome(User{Name: "Vali", Email: "vali-example.com"})
	fmt.Println("Xato:", err)                                           // to'liq xato matni (kontekst bilan)
	fmt.Println("ErrInvalidEmail mi?", errors.Is(err, ErrInvalidEmail)) // true — chunki %w bilan o'ralgan

	// ===== 2. Slugify — fuzz test qilinadigan funksiya =====
	fmt.Println("\n=== 2. Slugify ===")
	// []string{...} — string'lar slice'i. range bilan har birini aylanamiz.
	for _, s := range []string{"Salom, Dunyo!", "  Go   Dasturlash  ", "Kun-33: Testing!!!", "Ўзбекистон 2026"} {
		fmt.Printf("%-25q => %q\n", s, Slugify(s)) // %-25q — qo'shtirnoqli, 25 belgi, chapga tekislangan
	}

	// ===== 3. Golden test qilinadigan hisobot =====
	fmt.Println("\n=== 3. RenderReport ===")
	fmt.Print(RenderReport("Dekabr hisoboti", []Sale{ // []Sale{...} — slice literal
		{Product: "Olma", Qty: 10, Price: 2.5}, // har bir element — Sale struct
		{Product: "Non", Qty: 3, Price: 4},     // Price: 4 — float64 ga avtomatik mos keladi (konstanta)
		{Product: "Sut", Qty: 2, Price: 12.75}, // oxirgi elementdan keyin ham vergul SHART
	}))

	// ===== 4. httptest.NewServer — haqiqiy HTTP so'rov, lekin vaqtinchalik serverga =====
	fmt.Println("\n=== 4. httptest.NewServer ===")
	srv := httptest.NewServer(newMux()) // tasodifiy bo'sh portda server ochadi (masalan 127.0.0.1:41234)
	defer srv.Close()                   // defer — main tugaganda serverni yopamiz

	resp, err := http.Get(srv.URL + "/hello?name=Gopher") // srv.URL — "http://127.0.0.1:PORT"
	if err != nil {                                       // tarmoq xatosi bo'lsa
		fmt.Println("so'rov xatosi:", err)
		return
	}
	defer resp.Body.Close() // Body ni DOIM yopish kerak, aks holda ulanish "oqib ketadi" (leak)

	body, _ := io.ReadAll(resp.Body)                          // tanani to'liq o'qiymiz ([]byte)
	fmt.Printf("Status: %d, Body: %s", resp.StatusCode, body) // body allaqachon \n bilan tugaydi (Encoder qo'shadi)

	fmt.Println("\n💡 Endi testlarni ishga tushiring: go test -v -race ./...")
}
