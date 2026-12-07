// HTTP handler'larni test qilishning 2 usuli:
//  1. httptest.NewRecorder — tarmoqsiz: handler'ni oddiy funksiya kabi chaqiramiz. Juda tez.
//  2. httptest.NewServer   — haqiqiy HTTP server (localhost, tasodifiy port). "Uchidan-uchigacha" test.
package main

import (
	"encoding/json"     // javob JSON ini o'qish uchun
	"net/http"          // status kodlar, http.Get
	"net/http/httptest" // NewRecorder, NewRequest, NewServer
	"strings"           // strings.NewReader — POST tanasi uchun
	"testing"
)

// TestHelloHandler_Recorder — 1-usul: ResponseRecorder.
func TestHelloHandler_Recorder(t *testing.T) {
	tests := []struct {
		name       string // holat nomi
		method     string // HTTP metod
		url        string // so'rov manzili
		wantStatus int    // kutilgan status kodi
		wantBody   string // kutilgan "message" (faqat 200 holatida)
	}{
		{"ism bilan", http.MethodGet, "/hello?name=Ali", http.StatusOK, "Salom, Ali!"},
		{"ismsiz", http.MethodGet, "/hello", http.StatusBadRequest, ""},
		{"noto'g'ri metod", http.MethodPost, "/hello?name=Ali", http.StatusMethodNotAllowed, ""},
		{"mavjud bo'lmagan yo'l", http.MethodGet, "/yoq", http.StatusNotFound, ""},
	}

	mux := newMux() // haqiqiy router — xuddi production dagidek

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// NewRequest — test uchun *http.Request yasaydi (xato qaytarmaydi, xato bo'lsa panic qiladi).
			req := httptest.NewRequest(tc.method, tc.url, strings.NewReader(""))
			rec := httptest.NewRecorder() // rec — javobni xotirada "yozib oladigan" ResponseWriter

			mux.ServeHTTP(rec, req) // router'ni to'g'ridan-to'g'ri chaqiramiz — tarmoq yo'q!

			if rec.Code != tc.wantStatus { // rec.Code — yozilgan status kodi
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantStatus != http.StatusOK { // xato holatlarida tanani tekshirmaymiz
				return
			}

			// Content-Type to'g'rimi?
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}

			var resp helloResponse                                          // JSON shu struct'ga o'qiladi
			if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil { // &resp — Decode struct'ni to'ldirishi uchun pointer kerak
				t.Fatalf("JSON o'qib bo'lmadi: %v", err)
			}
			if resp.Message != tc.wantBody {
				t.Errorf("message = %q, want %q", resp.Message, tc.wantBody)
			}
		})
	}
}

// TestHelloHandler_Server — 2-usul: haqiqiy server, haqiqiy HTTP so'rov.
func TestHelloHandler_Server(t *testing.T) {
	if testing.Short() { // "go test -short" bilan ishga tushirilsa — sekin testlarni o'tkazib yuboramiz
		t.Skip("-short rejimida integratsion test o'tkazib yuborildi")
	}

	srv := httptest.NewServer(newMux()) // server ishga tushdi
	t.Cleanup(srv.Close)                // test tugagach server yopiladi (srv.Close — metod qiymati)

	// NewRequestWithContext — context bog'langan so'rov yasaydi.
	// t.Context() (Go 1.24+) — test tugashi bilan bekor qilinadigan context: so'rov "osilib" qolmaydi.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/hello?name=Gopher", nil)
	if err != nil {
		t.Fatal(err)
	}
	// srv.Client() — shu test serverga moslab sozlangan http.Client. Do — so'rovni tarmoq orqali yuboradi.
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() // tanani doim yopamiz

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body helloResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Message != "Salom, Gopher!" {
		t.Errorf("message = %q", body.Message)
	}
}
