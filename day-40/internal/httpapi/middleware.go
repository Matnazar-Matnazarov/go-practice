// Bu faylda middleware'lar bor. Middleware — handler'ni "o'rab", so'rovdan oldin/keyin ish qiladigan funksiya:
//
//	so'rov → requestID → logger → recoverer → rateLimit → handler
//
// Har biri bitta vazifani bajaradi (Single Responsibility) va ularni istalgan tartibda ulash mumkin.
package httpapi

import (
	"context"       // so'rov ID sini context'da uzatish
	"crypto/rand"   // rand.Text — tasodifiy ID
	"log/slog"      // log
	"net"           // net.SplitHostPort — IP ni ajratish
	"net/http"      // HTTP
	"runtime/debug" // debug.Stack — panic joyini logga yozish
	"time"          // davomiylik
)

// Middleware — http.Handler ni olib, yangi http.Handler qaytaradigan funksiya turi.
type Middleware func(http.Handler) http.Handler

// Chain — middleware'larni ulaydi. Chain(h, A, B, C) => A(B(C(h))) — so'rov avval A dan o'tadi.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	// Teskari tartibda o'raymiz: oxirgisi eng ichkarida bo'lishi uchun.
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// ---------------- Request ID ----------------

// requestIDKey — context kaliti uchun maxsus tur (Kun 35).
type requestIDKey struct{}

// RequestIDFrom — context'dan so'rov ID sini oladi ("" — yo'q).
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// RequestID — har bir so'rovga noyob ID beradi va javob header'iga qo'yadi.
// Foydasi: foydalanuvchi "xato chiqdi, ID: abc123" desa — loglardan aynan shu so'rovni topamiz.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID") // proksi (nginx) allaqachon bergan bo'lishi mumkin
		if id == "" || len(id) > 64 {      // yo'q yoki shubhali uzun — o'zimiz yaratamiz
			id = rand.Text()[:12] // rand.Text (Go 1.24+) — 26 belgili tasodifiy base32 satr; 12 tasi yetarli
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// ---------------- Logger ----------------

// statusRecorder — yozilgan status kodni eslab qoladi (Kun 34).
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Logger — har bir so'rovni loglaydi.
func Logger(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			logger.Info("http",
				"id", RequestIDFrom(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration", time.Since(start).Round(time.Microsecond),
			)
		})
	}
}

// ---------------- Recoverer ----------------

// Recoverer — handler ichidagi panic'ni ushlaydi: dastur yiqilmaydi, mijoz 500 oladi, logda stack trace bo'ladi.
// (net/http o'zi ham panic'ni ushlaydi, lekin ulanishni shunchaki uzadi — mijoz javob olmaydi.)
func Recoverer(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					// http.ErrAbortHandler — net/http'ning "ataylab to'xtatish" signali; uni qayta otamiz.
					if v == http.ErrAbortHandler {
						panic(v)
					}
					logger.Error("panic", "id", RequestIDFrom(r.Context()), "panic", v, "stack", string(debug.Stack()))
					writeError(w, http.StatusInternalServerError, "ichki server xatosi", "")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// ---------------- Rate limit ----------------

// Allower — limiter interfeysi (ratelimit.Limiter uni bajaradi; testda stub berish mumkin).
type Allower interface {
	Allow(key string) bool
}

// RateLimit — IP bo'yicha cheklov. Limit oshsa — 429 Too Many Requests + Retry-After.
func RateLimit(l Allower) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !l.Allow(clientIP(r)) {
				w.Header().Set("Retry-After", "1") // mijozga: "1 soniyadan keyin urinib ko'r"
				writeError(w, http.StatusTooManyRequests, "juda ko'p so'rov, keyinroq urinib ko'ring", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP — mijozning IP manzili.
//
// ⚠️ X-Forwarded-For header'iga KO'R-KO'RONA ishonmang: uni har kim yozib yuborishi mumkin
// (va rate limit'ni aylanib o'tadi). Faqat o'zingizning ishonchli proksingiz (nginx) ortida bo'lsangiz ishlating.
// Bu yerda TCP ulanishning haqiqiy manzilini olamiz.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr) // "192.168.1.5:54321" => "192.168.1.5"
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
