package main

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest" // fstest.MapFS — xotiradagi soxta fayl tizimi (testlar uchun)
	"time"
)

// newTestSite — muzlatilgan yil bilan sayt.
func newTestSite(t *testing.T) http.Handler {
	t.Helper()
	r, err := NewRenderer(content)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewSite(r, sampleBooks(), func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }).Routes()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestFormatSom(t *testing.T) {
	cases := map[int]string{
		0:        "0 so'm",
		999:      "999 so'm",
		1000:     "1 000 so'm",
		45000:    "45 000 so'm",
		1250000:  "1 250 000 so'm",
		-1500:    "-1 500 so'm",
		10000000: "10 000 000 so'm",
	}
	for in, want := range cases {
		if got := formatSom(in); got != want {
			t.Errorf("formatSom(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatDate(t *testing.T) {
	if got := formatDate(time.Date(2026, 3, 8, 23, 59, 0, 0, time.UTC)); got != "08.03.2026" {
		t.Errorf("got %q", got)
	}
}

// TestEmbed_FilesPresent — kerakli fayllar haqiqatan binarga joylanganmi?
func TestEmbed_FilesPresent(t *testing.T) {
	for _, name := range []string{"templates/layout.html", "templates/index.html", "templates/order_email.txt", "static/style.css"} {
		if _, err := fs.Stat(content, name); err != nil {
			t.Errorf("%s embed qilinmagan: %v", name, err)
		}
	}
}

func TestPages(t *testing.T) {
	h := newTestSite(t)
	tests := []struct {
		path       string
		wantStatus int
		wantIn     []string // javobda bo'lishi kerak
		wantNotIn  []string // javobda BO'LMASLIGI kerak
	}{
		{"/", 200, []string{"<title>Barcha kitoblar", "3 ta", "ABDULLA QODIRIY", "45 000 so&#39;m", `href="/books/1"`, "2026"}, nil},
		{"/books/1", 200, []string{"<h1>O&#39;tkan kunlar</h1>", "01.01.1926", "Arzon"}, []string{"Premium"}},
		{"/books/3", 200, []string{"Premium", "&lt;script&gt;"}, []string{"<script>alert('xss')"}},
		{"/search?q=qodiriy", 200, []string{"O&#39;tkan kunlar"}, []string{"Kecha va kunduz"}},
		{"/search?q=yoq-narsa", 200, []string{"Hech narsa topilmadi"}, nil},
		{"/books/999", 404, nil, nil},
		{"/books/abc", 404, nil, nil},
		{"/boshqa-sahifa", 404, nil, nil}, // {$} tufayli "/" boshqa yo'llarni ushlamaydi
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			rec := get(h, tc.path)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			body := rec.Body.String()
			for _, s := range tc.wantIn {
				if !strings.Contains(body, s) {
					t.Errorf("javobda %q yo'q", s)
				}
			}
			for _, s := range tc.wantNotIn {
				if strings.Contains(body, s) {
					t.Errorf("javobda %q bo'lmasligi kerak edi", s)
				}
			}
		})
	}
}

// TestSearch_XSSEscapedInAllContexts — eng muhim test: foydalanuvchi kiritgan <script> HECH QAYERDA xom holda chiqmaydi.
func TestSearch_XSSEscapedInAllContexts(t *testing.T) {
	rec := get(newTestSite(t), "/search?q=%3Cscript%3Ealert(1)%3C%2Fscript%3E") // q=<script>alert(1)</script>
	body := rec.Body.String()

	if strings.Contains(body, "<script>alert(1)") {
		t.Fatal("XSS: xom <script> sahifaga tushdi!")
	}
	for _, want := range []string{
		"&lt;script&gt;alert(1)&lt;/script&gt;",           // HTML matn
		"/search?q=%3cscript%3ealert%281%29",              // URL
		`"\u003cscript\u003ealert(1)\u003c/script\u003e"`, // JavaScript
	} {
		if !strings.Contains(body, want) {
			t.Errorf("kutilgan escape ko'rinishi yo'q: %s", want)
		}
	}
}

func TestStatic(t *testing.T) {
	rec := get(newTestSite(t), "/static/style.css")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("status=%d content-type=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

// TestRender_ErrorGives500 — shablon bajarilishida xato bo'lsa, yarim sahifa emas, toza 500.
// fstest.MapFS — haqiqiy fayllarsiz, xotirada "fayl tizimi" yasaymiz.
func TestRender_ErrorGives500(t *testing.T) {
	broken := fstest.MapFS{
		"templates/layout.html": {Data: []byte(`{{define "layout"}}<p>boshi</p>{{template "content" .}}{{end}}`)},
		// .Book nil, .Book.Title — nil pointer orqali maydonga murojaat => bajarilish xatosi
		"templates/index.html":  {Data: []byte(`{{define "content"}}{{.Book.Title}}{{end}}`)},
		"templates/book.html":   {Data: []byte(`{{define "content"}}ok{{end}}`)},
		"templates/search.html": {Data: []byte(`{{define "content"}}ok{{end}}`)},
	}
	r, err := NewRenderer(broken)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	r.Render(rec, http.StatusOK, "index.html", pageData{})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "boshi") {
		t.Error("yarim chizilgan sahifa klientga ketib qoldi — buffer ishlatilmagan")
	}
}

// TestNewRenderer_ParseError — shablonda sintaksis xatosi bo'lsa, dastur boshidayoq xato.
func TestNewRenderer_ParseError(t *testing.T) {
	broken := fstest.MapFS{
		"templates/layout.html": {Data: []byte(`{{define "layout"}}{{if}}{{end}}`)}, // {{if}} — shartsiz
		"templates/index.html":  {Data: []byte(``)},
	}
	if _, err := NewRenderer(broken); err == nil {
		t.Fatal("parse xatosi kutilgan edi")
	}
}

func TestOrderEmail(t *testing.T) {
	var buf bytes.Buffer // io.Writer — natijani xotiraga yozamiz
	err := RenderOrderEmail(&buf, OrderEmail{
		Customer:  "Ali",
		OrderID:   7,
		CreatedAt: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
		Items:     []OrderItem{{Name: "Kitob", Qty: 2, Price: 10000}},
		Note:      "Eshik oldiga qo'ying",
	})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"Assalomu alaykum, Ali!", "#7", "07.12.2026", "1. Kitob", "2 x 10 000 so'm", "Jami: 20 000 so'm", "Izoh: Eshik oldiga qo'ying", "oddiy (3-5 kun)"} {
		if !strings.Contains(out, want) {
			t.Errorf("emailda %q yo'q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Chegirma") { // Discount = 0 => blok chiqmasligi kerak
		t.Error("chegirma 0 bo'lsa ko'rinmasligi kerak")
	}
	if strings.Contains(out, "&#39;") { // text/template escape QILMAYDI
		t.Error("text/template HTML-escape qilmasligi kerak")
	}
}
