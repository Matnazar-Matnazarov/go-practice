package shortener

import (
	"crypto/rand" // kriptografik tasodifiylik: kodlarni taxmin qilib bo'lmasligi kerak
	"fmt"         // xato o'rash
)

// alphabet — kodda ishlatiladigan belgilar: 26 + 26 + 10 = 62 ta ("base62").
// URL'da maxsus ma'noga ega belgilar (/ ? # & =) yo'q — escape qilish shart emas.
const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// RandomCode — n belgili tasodifiy kod generatorini qaytaradi.
//
// 7 belgi => 62^7 ≈ 3.5 trillion variant. Tasodifan bir xil kod chiqish ehtimoli juda kichik,
// lekin NOL EMAS — shuning uchun Service to'qnashuvda (ErrCodeTaken) qayta urinadi.
//
// Funksiya qaytaruvchi funksiya: Service unga "kod generatori" sifatida bog'lanadi,
// testda esa o'rniga oldindan ma'lum kodlarni beradigan generator qo'yamiz.
func RandomCode(n int) func() (string, error) {
	return func() (string, error) {
		out := make([]byte, 0, n) // natija
		buf := make([]byte, n*2)  // tasodifiy baytlar uchun bufer (zaxira bilan)

		for len(out) < n {
			if _, err := rand.Read(buf); err != nil {
				return "", fmt.Errorf("tasodifiy bayt olib bo'lmadi: %w", err)
			}
			for _, b := range buf {
				// MODULO BIAS (qoldiq og'ishi) dan himoya:
				// bayt 0..255 (256 ta qiymat). 256 % 62 = 8 — agar shunchaki b % 62 qilsak,
				// dastlabki 8 ta belgi boshqalardan ko'proq chiqadi (tasodifiylik "og'adi").
				// Yechim — "rejection sampling": 62*4 = 248 dan katta baytlarni TASHLAB yuboramiz.
				// 0..247 oralig'ida har bir belgi aynan 4 martadan uchraydi — teng ehtimol.
				if b >= 248 {
					continue
				}
				out = append(out, alphabet[b%62])
				if len(out) == n {
					break
				}
			}
		}
		return string(out), nil
	}
}
