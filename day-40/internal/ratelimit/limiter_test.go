package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter_BurstThenRefill(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	l := New(2, 3, func() time.Time { return now }) // 2 token/soniya, chelak 3

	for i := range 3 { // burst: 3 ta so'rov darhol o'tadi
		if !l.Allow("ip1") {
			t.Fatalf("%d-so'rov o'tishi kerak edi", i+1)
		}
	}
	if l.Allow("ip1") { // 4-chisi — chelak bo'sh
		t.Fatal("4-so'rov rad etilishi kerak edi")
	}

	now = now.Add(500 * time.Millisecond) // 0.5 s × 2 = 1 token
	if !l.Allow("ip1") {
		t.Fatal("yarim soniyadan keyin 1 token bo'lishi kerak")
	}
	if l.Allow("ip1") {
		t.Fatal("token yana tugashi kerak")
	}

	now = now.Add(time.Hour) // juda ko'p vaqt — lekin chelak 3 dan oshmaydi
	allowed := 0
	for range 10 {
		if l.Allow("ip1") {
			allowed++
		}
	}
	if allowed != 3 {
		t.Errorf("uzoq tanaffusdan keyin %d ta o'tdi, want 3 (burst chegarasi)", allowed)
	}
}

func TestLimiter_KeysAreIndependent(t *testing.T) {
	now := time.Now()
	l := New(1, 1, func() time.Time { return now })
	if !l.Allow("a") || l.Allow("a") {
		t.Fatal("a: birinchisi o'tishi, ikkinchisi rad etilishi kerak")
	}
	if !l.Allow("b") { // boshqa IP — o'z chelagi
		t.Fatal("b ning chelagi alohida bo'lishi kerak")
	}
	if l.Len() != 2 {
		t.Errorf("Len = %d", l.Len())
	}
}
