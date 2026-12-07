// Bu faylda JWT (JSON Web Token) ni NOLDAN, faqat standart kutubxona bilan yozamiz.
// Maqsad — JWT ichida nima borligini TUSHUNISH. Production'da tekshirilgan kutubxona
// (masalan github.com/golang-jwt/jwt/v5) ishlatish tavsiya etiladi.
//
// JWT tuzilishi — nuqta bilan ajratilgan 3 qism:
//
//	xxxxx.yyyyy.zzzzz
//	  │     │     └── signature: HMAC-SHA256(header + "." + payload, maxfiy_kalit)
//	  │     └──────── payload (claims): {"sub":"ali","role":"user","exp":...}  — base64url
//	  └────────────── header: {"alg":"HS256","typ":"JWT"}                         — base64url
//
// ⚠️ Payload SHIFRLANMAGAN — faqat base64 qilingan! Har kim o'qiy oladi. Unga parol yoki maxfiy ma'lumot qo'ymang.
// Imzo faqat "o'zgartirilmagan"ligini kafolatlaydi.
package main

import (
	"crypto/hmac"     // hmac.New, hmac.Equal — kalitli imzo
	"crypto/sha256"   // sha256.New — HMAC ichidagi hash
	"encoding/base64" // base64.RawURLEncoding — URL-xavfsiz base64 ("+" va "/" o'rniga "-" va "_")
	"encoding/json"   // claims'ni JSON ga va aksincha
	"errors"          // sentinel xatolar
	"fmt"             // fmt.Errorf
	"strings"         // strings.Split
	"time"            // muddat (TTL) va hozirgi vaqt
)

// Xatolar. Middleware ularni 401 Unauthorized ga aylantiradi.
var (
	ErrInvalidToken = errors.New("token yaroqsiz")
	ErrExpiredToken = errors.New("token muddati tugagan")
)

// Claims — token ichidagi ma'lumotlar ("da'volar"). Qisqa nomlar — JWT standarti (RFC 7519).
type Claims struct {
	Subject   string `json:"sub"`  // sub — kim haqida (foydalanuvchi nomi yoki ID)
	Role      string `json:"role"` // role — bizning qo'shimcha maydonimiz ("user", "admin")
	IssuedAt  int64  `json:"iat"`  // iat — qachon berilgan (Unix vaqt, soniyalarda)
	ExpiresAt int64  `json:"exp"`  // exp — qachon tugaydi (Unix vaqt)
}

// jwtHeader — header qismi. Biz faqat HS256 ni qo'llab-quvvatlaymiz.
type jwtHeader struct {
	Alg string `json:"alg"` // algoritm
	Typ string `json:"typ"` // tur
}

// b64 — JWT standartidagi kodlash: URL-xavfsiz, "=" to'ldiruvchisiz.
var b64 = base64.RawURLEncoding

// TokenManager — token berish va tekshirish.
type TokenManager struct {
	secret []byte           // secret — maxfiy kalit. Faqat server biladi. Kamida 32 bayt!
	ttl    time.Duration    // ttl — "time to live": token qancha yashaydi (masalan 15 daqiqa)
	now    func() time.Time // now — vaqt manbai (testda muzlatamiz)
}

// NewTokenManager — konstruktor. Kalit juda qisqa bo'lsa xato qaytaradi (xavfsizlik).
func NewTokenManager(secret []byte, ttl time.Duration, now func() time.Time) (*TokenManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT kaliti kamida 32 bayt bo'lishi kerak")
	}
	return &TokenManager{secret: secret, ttl: ttl, now: now}, nil
}

// sign — berilgan matn uchun HMAC-SHA256 imzosini hisoblaydi.
func (m *TokenManager) sign(data string) []byte {
	mac := hmac.New(sha256.New, m.secret) // kalit bilan HMAC yaratamiz
	mac.Write([]byte(data))               // ma'lumotni "beramiz" (hash.Hash.Write hech qachon xato qaytarmaydi)
	return mac.Sum(nil)                   // Sum(nil) — natija baytlari (32 bayt)
}

// Issue — foydalanuvchi uchun yangi token yaratadi.
func (m *TokenManager) Issue(subject, role string) (string, error) {
	now := m.now()
	claims := Claims{
		Subject:   subject,
		Role:      role,
		IssuedAt:  now.Unix(),            // Unix() — 1970-01-01 dan beri o'tgan soniyalar
		ExpiresAt: now.Add(m.ttl).Unix(), // Add — vaqtga davomiylik qo'shadi
	}

	headerJSON, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"}) // Marshal — Go qiymati => JSON []byte
	if err != nil {
		return "", err
	}
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	// signingInput = base64(header) + "." + base64(payload) — aynan shu imzolanadi.
	signingInput := b64.EncodeToString(headerJSON) + "." + b64.EncodeToString(payloadJSON)
	signature := b64.EncodeToString(m.sign(signingInput))
	return signingInput + "." + signature, nil
}

// Parse — tokenni tekshiradi va ichidagi Claims'ni qaytaradi.
// Tekshiruv TARTIBI muhim: avval imzo (ishonch), keyin ma'lumot (muddat).
func (m *TokenManager) Parse(token string) (Claims, error) {
	parts := strings.Split(token, ".") // 3 qismga ajratamiz
	if len(parts) != 3 {
		return Claims{}, ErrInvalidToken
	}

	// 1. Header: algoritm AYNAN HS256 bo'lishi shart.
	// Mashhur hujum: hujumchi header'ga {"alg":"none"} yozib, imzosiz token yuboradi.
	// Agar server "header nima desa shunga ishonsa" — imzo tekshirilmay qoladi!
	headerJSON, err := b64.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var header jwtHeader
	if err := json.Unmarshal(headerJSON, &header); err != nil || header.Alg != "HS256" {
		return Claims{}, ErrInvalidToken
	}

	// 2. Imzo: biz o'zimiz hisoblagan imzo kelgan imzoga tengmi?
	gotSig, err := b64.DecodeString(parts[2])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	wantSig := m.sign(parts[0] + "." + parts[1])
	// hmac.Equal — constant-time solishtirish (timing attack'dan himoya, password.go dagi kabi).
	if !hmac.Equal(gotSig, wantSig) {
		return Claims{}, ErrInvalidToken // kimdir payload'ni o'zgartirgan yoki boshqa kalit bilan imzolagan
	}

	// 3. Payload: imzo to'g'ri — endi ma'lumotga ISHONSA bo'ladi.
	payloadJSON, err := b64.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var claims Claims
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}

	// 4. Muddat: exp o'tib ketganmi? !Before — "hozir exp dan oldin EMAS", ya'ni hozir >= exp.
	if !m.now().Before(time.Unix(claims.ExpiresAt, 0)) {
		return Claims{}, fmt.Errorf("%w (exp: %s)", ErrExpiredToken, time.Unix(claims.ExpiresAt, 0).UTC().Format(time.RFC3339))
	}
	return claims, nil
}
