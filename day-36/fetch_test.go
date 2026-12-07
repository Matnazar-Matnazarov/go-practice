package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// fastPolicy — haqiqiy tarmoq testi uchun juda qisqa kutishlar.
func fastPolicy() RetryPolicy {
	return RetryPolicy{MaxAttempts: 4, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond, Multiplier: 2}
}

// flakyServer — birinchi failN ta so'rovga status qaytaradi, keyin 200 "ok".
func flakyServer(t *testing.T, failN int32, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) <= failN {
			w.WriteHeader(status)
			return
		}
		fmt.Fprint(w, "ok")
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestFetchWithRetry(t *testing.T) {
	tests := []struct {
		name     string
		failN    int32
		status   int
		wantBody string
		wantHits int32
		wantCode int // 0 — xato kutilmaydi
	}{
		{"birinchi urinishda", 0, 0, "ok", 1, 0},
		{"503 dan keyin tiklanadi", 2, http.StatusServiceUnavailable, "ok", 3, 0},
		{"429 ham qayta urinadi", 1, http.StatusTooManyRequests, "ok", 2, 0},
		{"500 doimiy — urinishlar tugaydi", 100, http.StatusInternalServerError, "", 4, 500},
		{"404 — qayta urinilmaydi", 100, http.StatusNotFound, "", 1, 404},
		{"401 — qayta urinilmaydi", 100, http.StatusUnauthorized, "", 1, 401},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv, hits := flakyServer(t, tc.failN, tc.status)
			body, err := FetchWithRetry(context.Background(), srv.Client(), srv.URL, fastPolicy())

			if got := hits.Load(); got != tc.wantHits {
				t.Errorf("server so'rovlar = %d, want %d", got, tc.wantHits)
			}
			if tc.wantCode == 0 {
				if err != nil || body != tc.wantBody {
					t.Fatalf("body=%q err=%v", body, err)
				}
				return
			}
			var se *HTTPStatusError
			if !errors.As(err, &se) || se.Code != tc.wantCode {
				t.Fatalf("HTTPStatusError{%d} kutilgan edi, keldi: %v", tc.wantCode, err)
			}
		})
	}
}

// TestFetchWithRetry_NetworkError — server umuman yo'q: tarmoq xatosi qayta urinishga loyiq.
func TestFetchWithRetry_NetworkError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // serverni yopamiz — port endi bo'sh, ulanish rad etiladi

	_, err := FetchWithRetry(context.Background(), &http.Client{Timeout: time.Second}, url, fastPolicy())
	if !errors.Is(err, ErrRetriesExhausted) {
		t.Fatalf("tarmoq xatosida barcha urinishlar ishlatilishi kerak: %v", err)
	}
}
