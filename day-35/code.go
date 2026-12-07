// Kun 35: Authentication — parol hash'lash (PBKDF2), JWT va auth middleware.
// Ishga tushirish: go run .        Testlar: go test -v ./...
package main

import (
	"crypto/rand"       // rand.Read — demo uchun tasodifiy JWT kaliti
	"encoding/base64"   // token qismlarini o'qib ko'rsatish uchun
	"encoding/json"     // login javobidan tokenni o'qish uchun
	"fmt"               // chiqarish
	"io"                // io.ReadAll
	"net/http"          // HTTP so'rovlar
	"net/http/httptest" // vaqtinchalik server
	"os"                // os.Getenv
	"strings"           // strings.Split, strings.NewReader
	"time"              // time.Now, time.Minute
)

func main() {
	// ===== 1. Parol hash'lash =====
	fmt.Println("=== 1. Parol hash'lash (PBKDF2-SHA256) ===")
	hasher := PasswordHasher{Iterations: DefaultIterations}

	start := time.Now()
	h1, _ := hasher.Hash("maxfiy-parol-123") // demo — xatoni tashlab yuboramiz (_), real kodda TEKSHIRING
	fmt.Printf("Hash vaqti: %v (ataylab sekin!)\n", time.Since(start).Round(time.Millisecond))
	h2, _ := hasher.Hash("maxfiy-parol-123") // xuddi shu parol yana
	fmt.Println("1-hash:", h1)
	fmt.Println("2-hash:", h2)
	fmt.Println("Bir xil parol, lekin hash'lar har xil (salt tufayli):", h1 != h2)

	ok, _ := VerifyPassword("maxfiy-parol-123", h1)
	fmt.Println("To'g'ri parol tekshiruvi:", ok)
	ok, _ = VerifyPassword("noto'g'ri", h1)
	fmt.Println("Noto'g'ri parol tekshiruvi:", ok)

	// ===== 2. JWT =====
	fmt.Println("\n=== 2. JWT ===")
	secret := []byte(os.Getenv("JWT_SECRET")) // production: kalit muhit o'zgaruvchisidan (Kun 26)
	if len(secret) < 32 {
		secret = make([]byte, 32)
		_, _ = rand.Read(secret) // demo: har ishga tushishda yangi tasodifiy kalit
		fmt.Println("⚠️  JWT_SECRET berilmadi — tasodifiy kalit yaratildi (server qayta ishga tushsa eski tokenlar yaroqsiz bo'ladi)")
	}
	tm, err := NewTokenManager(secret, 15*time.Minute, time.Now)
	if err != nil {
		fmt.Println("xato:", err)
		return
	}

	token, _ := tm.Issue("ali", "user")
	fmt.Println("Token:", token)
	parts := strings.Split(token, ".")
	header, _ := base64.RawURLEncoding.DecodeString(parts[0])
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	fmt.Println("Header  (ochiq o'qiladi!):", string(header))
	fmt.Println("Payload (ochiq o'qiladi!):", string(payload))

	claims, err := tm.Parse(token)
	fmt.Printf("Parse: %+v, xato: %v\n", claims, err)

	// Hujumchi payload'dagi role'ni "admin" ga o'zgartirib ko'radi:
	fakePayload := base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), `"user"`, `"admin"`, 1)))
	_, err = tm.Parse(parts[0] + "." + fakePayload + "." + parts[2])
	fmt.Println("O'zgartirilgan token:", err) // imzo mos kelmaydi => token yaroqsiz

	// ===== 3. To'liq HTTP oqimi =====
	fmt.Println("\n=== 3. HTTP: register → login → /me → /admin ===")
	// Demo tez ishlashi uchun iteratsiya kamroq. PRODUCTION'DA DefaultIterations ishlating!
	srvAuth, err := NewAuthServer(NewUserStore(), tm, PasswordHasher{Iterations: 10_000})
	if err != nil {
		fmt.Println("xato:", err)
		return
	}
	srv := httptest.NewServer(srvAuth.Routes())
	defer srv.Close()

	// call — ichki yordamchi funksiya (closure): tashqaridagi srv o'zgaruvchisini "ko'radi".
	// So'rov yuboradi, natijani chiqaradi va javob tanasini qaytaradi.
	call := func(method, path, body, token string) []byte {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if token != "" { // token berilgan bo'lsa — Authorization header qo'shamiz
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req) // so'rovni yuboramiz
		if err != nil {
			fmt.Println("xato:", err)
			return nil
		}
		defer resp.Body.Close()       // tanani yopishni unutmaymiz
		b, _ := io.ReadAll(resp.Body) // tanani o'qiymiz
		fmt.Printf("%-6s %-9s → %d %s", method, path, resp.StatusCode, b)
		return b
	}

	call("POST", "/register", `{"username":"vali","password":"juda-maxfiy-parol"}`, "")
	call("POST", "/register", `{"username":"vali","password":"boshqa-parol-123"}`, "") // 409 — band
	call("POST", "/login", `{"username":"vali","password":"xato-parol"}`, "")          // 401
	call("GET", "/me", "", "")                                                         // 401 — tokensiz

	// To'g'ri login — javobdagi tokenni JSON dan o'qib olamiz.
	var loginResp struct { // anonim struct — faqat shu yerda kerak bo'lgan shakl
		Token string `json:"token"`
	}
	_ = json.Unmarshal(call("POST", "/login", `{"username":"vali","password":"juda-maxfiy-parol"}`, ""), &loginResp)
	call("GET", "/me", "", loginResp.Token)    // 200
	call("GET", "/admin", "", loginResp.Token) // 403 — oddiy user

	// Admin ro'yxatdan o'tadi va kiradi.
	call("POST", "/register", `{"username":"admin","password":"admin-paroli-uzun"}`, "")
	_ = json.Unmarshal(call("POST", "/login", `{"username":"admin","password":"admin-paroli-uzun"}`, ""), &loginResp)
	call("GET", "/admin", "", loginResp.Token) // 200
}
