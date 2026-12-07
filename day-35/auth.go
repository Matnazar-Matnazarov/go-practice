// Bu faylda autentifikatsiya va avtorizatsiya HTTP qatlami bor.
//
//   - Autentifikatsiya (authentication) — "SEN KIMSAN?"   → login + parol => token
//   - Avtorizatsiya   (authorization)  — "SENGA RUXSAT BORMI?" → token ichidagi role tekshiriladi
//
// Endpoint'lar:
//
//	POST /register   {"username","password"}   → 201
//	POST /login      {"username","password"}   → 200 {"token": "..."}
//	GET  /me         Authorization: Bearer ... → 200 (har qanday tizimga kirgan foydalanuvchi)
//	GET  /admin      Authorization: Bearer ... → 200 faqat role=admin, aks holda 403
package main

import (
	"context"       // context.WithValue — claims'ni so'rov bilan birga uzatish
	"encoding/json" // so'rov/javob JSON
	"errors"        // errors.Is
	"net/http"      // HTTP
	"strings"       // strings.CutPrefix
	"sync"          // sync.RWMutex
	"unicode/utf8"  // utf8.RuneCountInString
)

// ---------------- Foydalanuvchilar ombori ----------------

// user — saqlanadigan foydalanuvchi. PAROL EMAS, faqat uning HASH'i saqlanadi!
type user struct {
	Username     string // Username — login (noyob)
	PasswordHash string // PasswordHash — "pbkdf2-sha256$600000$salt$hash" ko'rinishidagi satr
	Role         string // Role — "user" yoki "admin"
}

// ErrUserExists — bunday login band.
var ErrUserExists = errors.New("foydalanuvchi allaqachon mavjud")

// UserStore — xotiradagi foydalanuvchilar ombori (Kun 34 dagi repository kabi).
type UserStore struct {
	mu    sync.RWMutex    // mu — map'ni parallel so'rovlardan himoyalaydi
	users map[string]user // users — username => user
}

// NewUserStore — bo'sh ombor.
func NewUserStore() *UserStore { return &UserStore{users: make(map[string]user)} }

// Add — yangi foydalanuvchi qo'shadi. Login band bo'lsa ErrUserExists.
func (s *UserStore) Add(u user) error {
	s.mu.Lock()                                   // yozish qulfi
	defer s.mu.Unlock()                           // funksiya oxirida ochiladi
	if _, exists := s.users[u.Username]; exists { // login band emasmi?
		return ErrUserExists
	}
	s.users[u.Username] = u // saqlaymiz
	return nil
}

// Get — login bo'yicha foydalanuvchi. ok=false bo'lsa topilmadi.
func (s *UserStore) Get(username string) (user, bool) {
	s.mu.RLock()               // o'qish qulfi (bir vaqtda ko'p o'quvchi mumkin)
	defer s.mu.RUnlock()       // o'qish qulfini ochish
	u, ok := s.users[username] // "comma ok": topilmasa ok=false, u — nol qiymat
	return u, ok
}

// ---------------- Context bilan ishlash ----------------

// ctxKey — context kaliti uchun MAXSUS tur. Nega oddiy string emas?
// Agar ikki xil paket ikkalasi ham "claims" string kalitini ishlatsa — to'qnashadi.
// O'z (eksport qilinmagan) turimiz bo'lsa — hech kim tasodifan bir xil kalit yarata olmaydi.
type ctxKey struct{}

// withClaims — context'ga claims qo'shadi va YANGI context qaytaradi (context o'zgarmas — immutable).
func withClaims(ctx context.Context, c Claims) context.Context {
	return context.WithValue(ctx, ctxKey{}, c)
}

// ClaimsFromContext — context'dan claims'ni oladi. ok=false — middleware'dan o'tmagan.
func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	// .(Claims) — "type assertion": interfeys ichidagi qiymat Claims turidami? ok — ha/yo'q.
	c, ok := ctx.Value(ctxKey{}).(Claims)
	return c, ok
}

// ---------------- HTTP server ----------------

// AuthServer — barcha bog'liqliklar bitta joyda.
type AuthServer struct {
	users     *UserStore     // users — foydalanuvchilar ombori
	tokens    *TokenManager  // tokens — JWT berish/tekshirish
	hasher    PasswordHasher // hasher — parol hash'lash sozlamalari
	dummyHash string         // dummyHash — mavjud bo'lmagan foydalanuvchi uchun "soxta" tekshiruv (pastda tushuntirilgan)
}

// NewAuthServer — server yaratadi. dummyHash ni bir marta oldindan hisoblaymiz.
func NewAuthServer(users *UserStore, tokens *TokenManager, hasher PasswordHasher) (*AuthServer, error) {
	dummy, err := hasher.Hash("dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	return &AuthServer{users: users, tokens: tokens, hasher: hasher, dummyHash: dummy}, nil
}

// Routes — marshrutlar. RequireAuth va RequireRole — middleware'lar, ular "zanjir" bo'lib o'raladi.
func (s *AuthServer) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /register", s.register) // ochiq
	mux.HandleFunc("POST /login", s.login)       // ochiq
	// RequireAuth(handler) — avval token tekshiriladi, keyin handler ishlaydi.
	mux.Handle("GET /me", s.RequireAuth(http.HandlerFunc(s.me)))
	// Ikki qavat: avval token (RequireAuth), keyin role (RequireRole). Tartib: tashqaridan ichkariga.
	mux.Handle("GET /admin", s.RequireAuth(RequireRole("admin", http.HandlerFunc(s.admin))))
	return mux
}

// credentials — register/login so'rov tanasi.
type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// writeJSON — Kun 34 dagi kabi kichik yordamchi.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// readCredentials — tanani o'qiydi va oddiy tekshiruvlarni bajaradi.
func readCredentials(w http.ResponseWriter, r *http.Request) (credentials, bool) {
	var c credentials
	r.Body = http.MaxBytesReader(w, r.Body, 1<<12) // 4 KB — login uchun yetarli
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON noto'g'ri"})
		return c, false
	}
	return c, true
}

// register — POST /register
func (s *AuthServer) register(w http.ResponseWriter, r *http.Request) {
	c, ok := readCredentials(w, r)
	if !ok {
		return
	}
	// Minimal qoidalar. Parol uzunligi — eng muhim xavfsizlik omili (murakkab qoidalardan ko'ra).
	if c.Username == "" || utf8.RuneCountInString(c.Password) < 8 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "login bo'sh bo'lmasin, parol kamida 8 belgi"})
		return
	}

	hash, err := s.hasher.Hash(c.Password) // parolni hash'laymiz — ochiq parol shu yerdan nariga o'tmaydi
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "ichki xato"})
		return
	}

	// Demo uchun: "admin" nomli foydalanuvchi admin bo'ladi. Real tizimda role faqat admin panel orqali beriladi!
	role := "user"
	if c.Username == "admin" {
		role = "admin"
	}

	if err := s.users.Add(user{Username: c.Username, PasswordHash: hash, Role: role}); err != nil {
		if errors.Is(err, ErrUserExists) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()}) // 409 Conflict
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "ichki xato"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"username": c.Username, "role": role})
}

// login — POST /login
func (s *AuthServer) login(w http.ResponseWriter, r *http.Request) {
	c, ok := readCredentials(w, r)
	if !ok {
		return
	}

	u, found := s.users.Get(c.Username)

	// MUHIM NOZIK JOY — "timing attack" va "user enumeration" dan himoya:
	// Agar foydalanuvchi topilmasa DARHOL javob qaytarsak, javob ~0 ms keladi.
	// Topilsa — hash tekshirish ~100+ ms. Hujumchi vaqtni o'lchab, qaysi loginlar MAVJUDLIGINI bilib oladi.
	// Shuning uchun topilmasa ham soxta hash bilan tekshiruv bajaramiz — vaqt bir xil bo'ladi.
	hash := s.dummyHash
	if found {
		hash = u.PasswordHash
	}
	valid, err := VerifyPassword(c.Password, hash)

	// Xabar DOIM bir xil: "login YOKI parol noto'g'ri". "Bunday login yo'q" deb aytmaymiz!
	if err != nil || !valid || !found {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login yoki parol noto'g'ri"})
		return
	}

	token, err := s.tokens.Issue(u.Username, u.Role)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "ichki xato"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token, "token_type": "Bearer"})
}

// me — GET /me: token egasi haqida ma'lumot.
func (s *AuthServer) me(w http.ResponseWriter, r *http.Request) {
	c, _ := ClaimsFromContext(r.Context()) // RequireAuth kafolatlaydi — claims bor
	writeJSON(w, http.StatusOK, map[string]any{"username": c.Subject, "role": c.Role, "expires_at": c.ExpiresAt})
}

// admin — GET /admin: faqat adminlar uchun.
func (s *AuthServer) admin(w http.ResponseWriter, r *http.Request) {
	c, _ := ClaimsFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]string{"message": "Xush kelibsiz, admin " + c.Subject + "!"})
}

// ---------------- Middleware ----------------

// RequireAuth — "Authorization: Bearer <token>" header'ini tekshiradi.
// Token to'g'ri bo'lsa — claims'ni context'ga qo'yib, keyingi handler'ni chaqiradi.
func (s *AuthServer) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// strings.CutPrefix(s, prefix) — s prefix bilan boshlansa, qolgan qismini va true qaytaradi.
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			// WWW-Authenticate — standart bo'yicha 401 javobida mijozga "qanday autentifikatsiya kerak"ligini aytadi.
			w.Header().Set("WWW-Authenticate", `Bearer realm="day-35"`)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "token kerak"})
			return
		}

		claims, err := s.tokens.Parse(token)
		if err != nil {
			msg := "token yaroqsiz"
			if errors.Is(err, ErrExpiredToken) { // mijozga muddati tugaganini aytish foydali: u qayta login qiladi
				msg = "token muddati tugagan"
			}
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": msg})
			return
		}

		// r.WithContext — yangi context bilan so'rovning NUSXASINI yaratadi.
		next.ServeHTTP(w, r.WithContext(withClaims(r.Context(), claims)))
	})
}

// RequireRole — token egasining roli mos kelmasa 403 Forbidden.
// 401 va 403 farqi: 401 — "kimligingni bilmayman", 403 — "kimligingni bilaman, lekin ruxsat yo'q".
func RequireRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := ClaimsFromContext(r.Context())
		if !ok || c.Role != role {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "ruxsat yo'q"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
