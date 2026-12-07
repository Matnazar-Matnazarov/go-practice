// Bu fayl retry'ni HTTP client bilan birlashtiradi: qaysi xatolar qayta urinishga ARZIYDI, qaysilari yo'q.
package main

import (
	"context"  // so'rovga timeout/bekor qilish berish uchun
	"fmt"      // xato matnlari
	"io"       // io.ReadAll, io.LimitReader
	"net/http" // HTTP client
)

// HTTPStatusError — server xato status qaytardi. Turi bor — chaqiruvchi errors.As bilan status kodni oladi.
type HTTPStatusError struct {
	Code int // Code — HTTP status kodi (404, 503, ...)
}

// Error — error interfeysi. http.StatusText(503) => "Service Unavailable".
func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("HTTP %d %s", e.Code, http.StatusText(e.Code))
}

// isRetryableStatus — qaysi status kodlarda qayta urinish mantiqli?
//
//	429 Too Many Requests   — "sekinroq": kutib urinish mumkin
//	5xx (500, 502, 503, 504) — server tomonidagi (ko'pincha vaqtinchalik) xatolar
//	4xx (400, 401, 404, ...) — MIJOZ xatosi: qayta yuborsak ham xuddi shu javob keladi => doimiy xato
func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500
}

// FetchWithRetry — GET so'rovni retry siyosati bilan yuboradi va javob tanasini qaytaradi.
func FetchWithRetry(ctx context.Context, client *http.Client, url string, p RetryPolicy) (string, error) {
	var body string // closure ichida to'ldiriladi (op faqat error qaytaradi, natijani shu o'zgaruvchi orqali olamiz)

	err := Retry(ctx, p, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return Permanent(err) // URL noto'g'ri — qayta urinish befoyda
		}

		resp, err := client.Do(req)
		if err != nil {
			return err // tarmoq xatosi (ulanish rad etildi, timeout) — odatda vaqtinchalik => qayta urinamiz
		}
		defer resp.Body.Close() // har bir urinishda tanani yopamiz (ulanish qayta ishlatilishi uchun)

		if resp.StatusCode >= 400 {
			// Tanani o'qib tashlaymiz: Go HTTP client ulanishni qayta ishlatishi (keep-alive) uchun tana oxirigacha o'qilgan bo'lishi kerak.
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
			statusErr := &HTTPStatusError{Code: resp.StatusCode}
			if isRetryableStatus(resp.StatusCode) {
				return statusErr // vaqtinchalik — Retry yana urinadi
			}
			return Permanent(statusErr) // doimiy — Retry darhol to'xtaydi
		}

		data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // ko'pi bilan 1 MB o'qiymiz (xotiradan himoya)
		if err != nil {
			return err // tana o'qishda uzilish — qayta urinamiz
		}
		body = string(data) // natijani tashqi o'zgaruvchiga yozamiz
		return nil          // muvaffaqiyat
	})
	return body, err
}
