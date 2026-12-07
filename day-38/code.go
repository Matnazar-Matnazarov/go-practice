// Kun 38: Templates va embed — text/template, html/template (XSS himoyasi), embed.FS.
//
// Ishga tushirish:
//
//	go run .          — demo (terminalda)
//	go run . -serve   — haqiqiy veb-sayt: http://localhost:8080
package main

import (
	"flag"                       // -serve bayrog'i (Kun 24)
	"fmt"                        // chiqarish
	htmltemplate "html/template" // ALIAS (taxallus): ikki xil "template" paketini bitta faylda ishlatish uchun
	"io"                         // io.ReadAll
	"log"                        // log.Fatal
	"net/http"                   // server
	"net/http/httptest"          // demo so'rovlar
	"os"                         // os.Stdout
	"strings"                    // strings.Index
	texttemplate "text/template" // ikkinchi alias
	"time"                       // vaqt
)

func main() {
	serve := flag.Bool("serve", false, "veb-saytni :8080 da ishga tushirish")
	flag.Parse()

	// Shablonlar dastur boshida parse qilinadi — xato bo'lsa darhol bilamiz.
	renderer, err := NewRenderer(content)
	if err != nil {
		log.Fatal(err)
	}
	site := NewSite(renderer, sampleBooks(), time.Now)
	handler, err := site.Routes()
	if err != nil {
		log.Fatal(err)
	}

	if *serve {
		fmt.Println("🌐 http://localhost:8080  (Ctrl+C — to'xtatish)")
		srv := &http.Server{Addr: ":8080", Handler: handler, ReadHeaderTimeout: 5 * time.Second}
		log.Fatal(srv.ListenAndServe())
	}

	demoEscaping()
	demoEmail()
	demoWeb(handler)
}

// demoEscaping — text/template va html/template farqi: bir xil shablon, bir xil xavfli ma'lumot.
func demoEscaping() {
	fmt.Println("=== 1. text/template vs html/template ===")
	const src = `<p>Salom, {{.}}!</p>` + "\n"          // const — o'zgarmas matn
	evil := `<script>alert("parolingni ber")</script>` // hujumchi "ismi"

	// Must — xato bo'lsa panic; bu yerda shablon qattiq yozilgan, xato bo'lmaydi.
	tt := texttemplate.Must(texttemplate.New("t").Parse(src))
	ht := htmltemplate.Must(htmltemplate.New("h").Parse(src))

	fmt.Print("text/template: ")
	_ = tt.Execute(os.Stdout, evil) // ❌ <script> shundayligicha — brauzer uni BAJARADI
	fmt.Print("html/template: ")
	_ = ht.Execute(os.Stdout, evil) // ✅ &lt;script&gt; — brauzer uni oddiy MATN sifatida ko'rsatadi

	// template.HTML — "bu HTML ga ishonaman, escape qilma" degan tur. FAQAT o'zingiz yozgan, ishonchli HTML uchun!
	fmt.Print("template.HTML: ")
	_ = ht.Execute(os.Stdout, htmltemplate.HTML("<b>qalin</b>")) // escape qilinmaydi
}

// demoEmail — text/template bilan email matni.
func demoEmail() {
	fmt.Println("\n=== 2. text/template: buyurtma emaili ===")
	err := RenderOrderEmail(os.Stdout, OrderEmail{
		Customer:  "Ali Valiyev",
		OrderID:   1042,
		CreatedAt: time.Date(2026, 12, 7, 14, 30, 0, 0, time.UTC),
		Items: []OrderItem{
			{Name: "O'tkan kunlar", Qty: 1, Price: 45000},
			{Name: "Go Programming", Qty: 2, Price: 189000},
		},
		Discount: 20000,
		Express:  true,
	})
	if err != nil {
		fmt.Println("xato:", err)
	}
}

// demoWeb — sayt sahifalarini httptest orqali so'rab, muhim qismlarini ko'rsatadi.
func demoWeb(h http.Handler) {
	fmt.Println("\n=== 3. html/template + embed.FS: veb-sayt ===")
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		body, _ := io.ReadAll(rec.Body)
		return rec.Code, string(body)
	}

	code, body := get("/")
	fmt.Printf("GET /                → %d, <title>: %s\n", code, between(body, "<title>", "</title>"))

	code, body = get("/books/3")
	fmt.Printf("GET /books/3         → %d, tavsif: %s\n", code, between(body, `<p class="desc">`, "</p>"))

	code, body = get(`/search?q=<script>alert(1)</script>`)
	fmt.Printf("GET /search?q=<script>… → %d\n", code)
	fmt.Println("  HTML konteksti:", between(body, "<h1>", "</h1>"))
	fmt.Println("  URL konteksti: ", between(body, `<p><a href="`, `">`))
	fmt.Println("  JS konteksti:  ", between(body, "const lastQuery = ", ";"))

	code, body = get("/static/style.css")
	fmt.Printf("GET /static/style.css → %d, %d bayt (embed.FS dan)\n", code, len(body))

	code, _ = get("/books/999")
	fmt.Printf("GET /books/999       → %d\n", code)
	fmt.Println("\n💡 Brauzerda ko'rish: go run . -serve")
}

// between — s ichida start va end orasidagi birinchi matnni qaytaradi (demo uchun kichik yordamchi).
func between(s, start, end string) string {
	i := strings.Index(s, start) // start qayerda boshlanadi (-1 — yo'q)
	if i < 0 {
		return ""
	}
	s = s[i+len(start):]       // start dan keyingi qism
	j := strings.Index(s, end) // end qayerda
	if j < 0 {
		return s
	}
	return strings.TrimSpace(s[:j])
}
