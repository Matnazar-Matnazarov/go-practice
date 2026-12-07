package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newTestAuth — tez hasher va muzlatilmagan soat bilan to'liq router.
func newTestAuth(t *testing.T) http.Handler {
	t.Helper()
	tm, err := NewTokenManager(testSecret, time.Minute, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewAuthServer(NewUserStore(), tm, testHasher)
	if err != nil {
		t.Fatal(err)
	}
	return s.Routes()
}

// send — so'rov yuborib, recorder qaytaradi.
func send(h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// loginToken — ro'yxatdan o'tib, login qilib, token qaytaradi.
func loginToken(t *testing.T, h http.Handler, username, password string) string {
	t.Helper()
	body := `{"username":"` + username + `","password":"` + password + `"}`
	if rec := send(h, "POST", "/register", body, ""); rec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	rec := send(h, "POST", "/login", body, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Token == "" {
		t.Fatalf("token yo'q: %s", rec.Body)
	}
	return resp.Token
}

func TestRegister(t *testing.T) {
	h := newTestAuth(t)
	tests := []struct {
		name, body string
		want       int
	}{
		{"muvaffaqiyat", `{"username":"ali","password":"12345678"}`, http.StatusCreated},
		{"takroriy", `{"username":"ali","password":"87654321"}`, http.StatusConflict},
		{"qisqa parol", `{"username":"vali","password":"123"}`, http.StatusUnprocessableEntity},
		{"loginsiz", `{"username":"","password":"12345678"}`, http.StatusUnprocessableEntity},
		{"buzuq JSON", `{`, http.StatusBadRequest},
	}
	// Diqqat: bu yerda t.Parallel YO'Q — "takroriy" holati "muvaffaqiyat" dan KEYIN ishlashi shart (umumiy h).
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if rec := send(h, "POST", "/register", tc.body, ""); rec.Code != tc.want {
				t.Errorf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

// TestLogin_SameErrorForUnknownUserAndWrongPassword — xabar bir xil bo'lishi kerak (user enumeration'dan himoya).
func TestLogin_SameErrorForUnknownUserAndWrongPassword(t *testing.T) {
	h := newTestAuth(t)
	send(h, "POST", "/register", `{"username":"ali","password":"12345678"}`, "")

	wrongPass := send(h, "POST", "/login", `{"username":"ali","password":"xato-parol"}`, "")
	unknownUser := send(h, "POST", "/login", `{"username":"yoq","password":"12345678"}`, "")

	if wrongPass.Code != http.StatusUnauthorized || unknownUser.Code != http.StatusUnauthorized {
		t.Fatalf("ikkalasi ham 401 bo'lishi kerak: %d, %d", wrongPass.Code, unknownUser.Code)
	}
	if wrongPass.Body.String() != unknownUser.Body.String() {
		t.Errorf("xabarlar farq qiladi — hujumchi qaysi login mavjudligini bilib oladi:\n%s\n%s", wrongPass.Body, unknownUser.Body)
	}
}

func TestProtectedRoutes(t *testing.T) {
	h := newTestAuth(t)
	userToken := loginToken(t, h, "ali", "ali-paroli-123")
	adminToken := loginToken(t, h, "admin", "admin-paroli-123")

	// Xuddi shu kalit, lekin ttl MANFIY => token yaratilgan zahoti eskirgan bo'ladi.
	expiredTM, _ := NewTokenManager(testSecret, -time.Minute, time.Now)
	expired, _ := expiredTM.Issue("ali", "user")

	tests := []struct {
		name, path, token string
		want              int
		wantInBody        string
	}{
		{"me: tokensiz", "/me", "", 401, "token kerak"},
		{"me: soxta token", "/me", "abc.def.ghi", 401, "yaroqsiz"},
		{"me: eskirgan", "/me", expired, 401, "muddati tugagan"},
		{"me: user", "/me", userToken, 200, `"username":"ali"`},
		{"admin: user", "/admin", userToken, 403, "ruxsat yo'q"},
		{"admin: admin", "/admin", adminToken, 200, "Xush kelibsiz"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := send(h, "GET", tc.path, "", tc.token)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tc.wantInBody) {
				t.Errorf("body %s ichida %q yo'q", rec.Body, tc.wantInBody)
			}
			if tc.want == 401 && rec.Header().Get("WWW-Authenticate") == "" { // standart header bormi?
				t.Error("401 javobida WWW-Authenticate header bo'lishi kerak")
			}
		})
	}
}

// TestPasswordNotStoredInPlainText — omborda ochiq parol yo'qligini tekshiramiz.
func TestPasswordNotStoredInPlainText(t *testing.T) {
	store := NewUserStore()
	tm, _ := NewTokenManager(testSecret, time.Minute, time.Now)
	s, _ := NewAuthServer(store, tm, testHasher)
	send(s.Routes(), "POST", "/register", `{"username":"ali","password":"juda-maxfiy-parol"}`, "")

	u, ok := store.Get("ali")
	if !ok {
		t.Fatal("foydalanuvchi saqlanmadi")
	}
	if strings.Contains(u.PasswordHash, "juda-maxfiy-parol") {
		t.Fatal("parol ochiq holda saqlangan!")
	}
}
