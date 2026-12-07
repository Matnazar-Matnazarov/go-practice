package main

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

// testSecret — 32 baytli test kaliti. strings.Repeat — "k" ni 32 marta takrorlaydi.
var testSecret = []byte(strings.Repeat("k", 32))

// newTM — berilgan "hozirgi vaqt" bilan TokenManager. now — pointer: testda vaqtni oldinga "suramiz".
func newTM(t *testing.T, now *time.Time) *TokenManager {
	t.Helper()
	tm, err := NewTokenManager(testSecret, time.Minute, func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func TestNewTokenManager_ShortSecret(t *testing.T) {
	if _, err := NewTokenManager([]byte("qisqa"), time.Minute, time.Now); err == nil {
		t.Fatal("qisqa kalit rad etilishi kerak edi")
	}
}

func TestIssueAndParse(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	tm := newTM(t, &now)

	token, err := tm.Issue("ali", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(token, ".") != 2 { // JWT — 3 qism, 2 ta nuqta
		t.Fatalf("token formati: %s", token)
	}

	c, err := tm.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	want := Claims{Subject: "ali", Role: "admin", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Minute).Unix()}
	if c != want {
		t.Errorf("got %+v, want %+v", c, want)
	}
}

// TestParse_Expired — vaqtni "oldinga suramiz" va token eskirganini tekshiramiz. Haqiqiy kutish (Sleep) YO'Q!
func TestParse_Expired(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	tm := newTM(t, &now)
	token, _ := tm.Issue("ali", "user")

	now = now.Add(59 * time.Second) // 59 soniya o'tdi — hali yaroqli
	if _, err := tm.Parse(token); err != nil {
		t.Fatalf("59 soniyada yaroqli bo'lishi kerak edi: %v", err)
	}

	now = now.Add(time.Second) // aniq 60 soniya — muddat tugadi (exp <= hozir)
	if _, err := tm.Parse(token); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("ErrExpiredToken kutilgan edi, keldi: %v", err)
	}
}

// TestParse_Attacks — hujum ssenariylari: hammasi ErrInvalidToken bilan rad etilishi kerak.
func TestParse_Attacks(t *testing.T) {
	now := time.Now()
	tm := newTM(t, &now)
	token, _ := tm.Issue("ali", "user")
	parts := strings.Split(token, ".")
	enc := base64.RawURLEncoding

	// Boshqa kalit bilan imzolangan token.
	otherTM, _ := NewTokenManager([]byte(strings.Repeat("x", 32)), time.Minute, time.Now)
	otherToken, _ := otherTM.Issue("ali", "user")

	// Payload o'zgartirilgan (role: user => admin), imzo eskisi.
	payload, _ := enc.DecodeString(parts[1])
	tamperedPayload := enc.EncodeToString([]byte(strings.Replace(string(payload), "user", "admin", 1)))

	// alg: none hujumi — imzosiz token.
	noneHeader := enc.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))

	cases := map[string]string{
		"bo'sh":                  "",
		"2 qism":                 parts[0] + "." + parts[1],
		"boshqa kalit":           otherToken,
		"payload o'zgartirilgan": parts[0] + "." + tamperedPayload + "." + parts[2],
		"alg none":               noneHeader + "." + parts[1] + ".",
		"imzo base64 emas":       parts[0] + "." + parts[1] + ".!!!",
		"header JSON emas":       enc.EncodeToString([]byte("salom")) + "." + parts[1] + "." + parts[2],
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := tm.Parse(tok); !errors.Is(err, ErrInvalidToken) {
				t.Errorf("ErrInvalidToken kutilgan edi, keldi: %v", err)
			}
		})
	}
}
