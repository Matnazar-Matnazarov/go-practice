// Bu faylda oddiy HTTP handler bor. Uni net/http/httptest paketi bilan
// haqiqiy port ochmasdan (yoki vaqtinchalik port ochib) test qilamiz.
package main

import (
	"encoding/json" // json.NewEncoder — Go qiymatini JSON ga aylantirib yozish uchun
	"net/http"      // HTTP server, handler, status kodlar
)

// helloResponse — javob tanasi (body) ning shakli.
// `json:"message"` — "struct tag": JSON da maydon nomi "message" bo'lishini aytadi.
type helloResponse struct {
	Message string `json:"message"` // Message — salomlashuv matni
}

// helloHandler — GET /hello?name=Ali so'roviga javob beradi.
// w — javob yozadigan joy; r — kelgan so'rov haqidagi barcha ma'lumot.
func helloHandler(w http.ResponseWriter, r *http.Request) {
	// r.URL.Query() — "?name=Ali&age=20" qismini map ko'rinishida beradi.
	// .Get("name") — "name" kalitining birinchi qiymati; yo'q bo'lsa "" (bo'sh string).
	name := r.URL.Query().Get("name")

	// name bo'sh bo'lsa — 400 Bad Request (mijoz xatosi) qaytaramiz.
	if name == "" {
		http.Error(w, "name parametri kerak", http.StatusBadRequest) // http.Error — matnli xato javobi
		return                                                       // return — handler shu yerda tugaydi
	}

	// Header ni body yozishdan OLDIN o'rnatish kerak, keyin o'zgartirib bo'lmaydi.
	w.Header().Set("Content-Type", "application/json")

	// json.NewEncoder(w) — to'g'ridan-to'g'ri w ga JSON yozuvchi encoder yaratadi.
	// Encode — struct ni JSON ga aylantirib yozadi. Status avtomatik 200 OK bo'ladi.
	// Xato bo'lsa (masalan mijoz ulanishni uzgan) — qila oladigan ishimiz kam, shunchaki chiqamiz.
	if err := json.NewEncoder(w).Encode(helloResponse{Message: "Salom, " + name + "!"}); err != nil {
		return
	}
}

// newMux — barcha marshrutlarni (route) ro'yxatdan o'tkazgan router qaytaradi.
// Router ni alohida funksiyada yaratish testlar uchun juda qulay:
// test xuddi shu router ni olib, unga so'rov yuboradi.
func newMux() *http.ServeMux {
	mux := http.NewServeMux() // NewServeMux — yangi, bo'sh router
	// "GET /hello" — Go 1.22+ dagi naqsh: faqat GET metodi va /hello yo'li.
	// Boshqa metod (masalan POST) kelsa, router o'zi 405 Method Not Allowed qaytaradi.
	mux.HandleFunc("GET /hello", helloHandler)
	return mux // tayyor router
}
