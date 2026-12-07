// Bu fayl embed.FS va html/template ni bog'laydi.
package main

import (
	"bytes"         // bytes.Buffer — shablonni avval xotiraga yozish uchun
	"embed"         // embed.FS — fayllarni binar ichiga joylash
	"fmt"           // xato matnlari
	"html/template" // XAVFSIZ HTML shablonlar (avtomatik escape)
	"io/fs"         // fs.FS — umumiy "fayl tizimi" interfeysi, fs.Sub
	"net/http"      // ResponseWriter
)

// content — templates/ va static/ papkalari binar ICHIGA joylangan.
//
// //go:embed — maxsus direktiva (izoh EMAS!). Qoidalari:
//   - "//" va "go:embed" orasida BO'SHLIQ bo'lmasligi kerak;
//   - u paket darajasidagi o'zgaruvchi ustida turadi;
//   - "embed" paketi import qilingan bo'lishi kerak;
//   - yo'llar shu .go fayl joylashgan papkaga nisbatan; ".." ishlatib bo'lmaydi.
//
// Natija: "go build" qilingan BITTA fayl ichida shablonlar ham, CSS ham bor.
// Serverga faqat binarni ko'chirish yetarli — templates/ papkasini unutib qoldirish xavfi yo'q.
//
//go:embed templates static
var content embed.FS

// pageData — barcha HTML sahifalarga beriladigan ma'lumot.
type pageData struct {
	Query string // Query — qidiruv so'zi (header'dagi formada ham ko'rsatiladi)
	Year  int    // Year — footer uchun
	Books []Book // Books — ro'yxat sahifalari uchun
	Book  *Book  // Book — bitta kitob sahifasi uchun (pointer: yo'q bo'lsa nil, {{with}} uni tekshiradi)
}

// Renderer — har bir sahifa uchun oldindan tayyorlangan (parse qilingan) shablonlar.
type Renderer struct {
	pages map[string]*template.Template // "index.html" => layout + index birlashgan shablon
}

// NewRenderer — shablonlarni DASTUR BOSHIDA bir marta parse qiladi.
// Har so'rovda parse qilish — sekin; xato bo'lsa esa dastur ishga tushishidayoq bilinadi (fail fast).
func NewRenderer(fsys fs.FS) (*Renderer, error) {
	r := &Renderer{pages: make(map[string]*template.Template)}

	// Nega har sahifa uchun ALOHIDA shablon? Har bir sahifa o'zining "title" va "content" ini e'lon qiladi.
	// Hammasini bitta shablonga yuklasak — oxirgi yuklangan fayldagi "content" qolganlarini bosib ketadi.
	for _, page := range []string{"index.html", "book.html", "search.html"} {
		// template.New("") — bo'sh shablon. Funcs — FuncMap ni PARSE'DAN OLDIN qo'shish shart,
		// aks holda parser "upper" ni tanimaydi va xato beradi.
		t, err := template.New(page).
			Funcs(funcMap).
			ParseFS(fsys, "templates/layout.html", "templates/"+page) // ParseFS — fs.FS dan o'qiydi
		if err != nil {
			return nil, fmt.Errorf("%s shablonini o'qib bo'lmadi: %w", page, err)
		}
		r.pages[page] = t
	}
	return r, nil
}

// Render — sahifani chizadi.
//
// MUHIM: avval bytes.Buffer ga yozamiz, keyin klientga. Nega?
// Agar to'g'ridan-to'g'ri w ga yozsak va shablon O'RTASIDA xato chiqsa — yarim sahifa allaqachon ketgan,
// status 200 yuborilgan, endi 500 qaytarib bo'lmaydi. Buffer bilan: xato bo'lsa — toza 500 xato sahifasi.
func (r *Renderer) Render(w http.ResponseWriter, status int, page string, data pageData) {
	t, ok := r.pages[page]
	if !ok {
		http.Error(w, "shablon topilmadi: "+page, http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer // nol qiymati tayyor
	// ExecuteTemplate(yozuvchi, shablon nomi, ma'lumot) — "layout" nomli shablonni data bilan bajaradi.
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, "sahifani chizib bo'lmadi", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w) // buferdagi tayyor HTML ni klientga
}

// staticHandler — embed qilingan static/ papkasini /static/ yo'lida tarqatadi.
func staticHandler() (http.Handler, error) {
	// fs.Sub — "static" papkasini yangi FS ning ildizi qiladi: "static/style.css" => "style.css".
	sub, err := fs.Sub(content, "static")
	if err != nil {
		return nil, err
	}
	// http.FileServerFS (Go 1.22+) — fs.FS dan fayl tarqatuvchi handler.
	// http.StripPrefix — URL dan "/static" ni olib tashlaydi: "/static/style.css" => "/style.css".
	return http.StripPrefix("/static", http.FileServerFS(sub)), nil
}
