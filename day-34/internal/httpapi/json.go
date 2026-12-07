// Bu faylda JSON o'qish/yozish uchun yordamchi funksiyalar bor.
// Ularni alohida yozish takrorlanishni yo'qotadi: har handler'da bir xil 10 qator yozilmaydi.
package httpapi

import (
	"encoding/json" // JSON kodlash/dekodlash
	"errors"        // errors.As, errors.Is
	"fmt"           // xato matnlari
	"io"            // io.EOF
	"net/http"      // ResponseWriter, MaxBytesReader
)

// maxBodyBytes — so'rov tanasining maksimal hajmi (1 MB).
// 1 << 20 — "1 ni 20 bit chapga surish" = 2^20 = 1 048 576 bayt.
// Cheklov bo'lmasa, yomon niyatli mijoz 10 GB yuborib serverni xotirasiz qoldirishi mumkin.
const maxBodyBytes = 1 << 20

// errorResponse — barcha xato javoblarining bir xil shakli. Mijoz uchun qulay: doim {"error": "..."}.
type errorResponse struct {
	Error string `json:"error"`           // Error — odam o'qiy oladigan xabar
	Field string `json:"field,omitempty"` // Field — qaysi maydon xato. omitempty: bo'sh bo'lsa JSON ga YOZILMAYDI
}

// writeJSON — istalgan qiymatni JSON qilib, berilgan status bilan yozadi.
// v any — "har qanday tur" (any = interface{} ning qisqa nomi).
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8") // 1. header
	w.WriteHeader(status)                                             // 2. status (faqat BIR marta yoziladi!)
	_ = json.NewEncoder(w).Encode(v)                                  // 3. tana. Xatoni ataylab e'tiborsiz qoldiramiz (_ =): header allaqachon ketgan
}

// writeError — xato javobini yozadi.
func writeError(w http.ResponseWriter, status int, msg, field string) {
	writeJSON(w, status, errorResponse{Error: msg, Field: field})
}

// decodeJSON — so'rov tanasini dst ga o'qiydi va xavfsizlik tekshiruvlarini bajaradi.
// dst — pointer bo'lishi SHART (masalan &req), aks holda Decode uni to'ldira olmaydi.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	// MaxBytesReader — tanani o'rab oladi: 1 MB dan oshsa o'qish xato beradi.
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body) // oqimdan (stream) o'qiydigan dekoder
	dec.DisallowUnknownFields()    // {"titel": "..."} kabi xato yozilgan maydonlarni RAD etadi (jim e'tiborsiz qoldirmaydi)

	if err := dec.Decode(dst); err != nil {
		// errors.As — xato zanjirida berilgan TURdagi xatoni qidiradi va topsa, o'zgaruvchiga yozadi.
		var syntaxErr *json.SyntaxError      // JSON sintaksis xatosi (masalan vergul yetishmaydi)
		var typeErr *json.UnmarshalTypeError // tur mos emas (masalan "year": "abc")
		var maxErr *http.MaxBytesError       // hajm oshib ketdi
		switch {
		case errors.As(err, &syntaxErr):
			return fmt.Errorf("JSON sintaksis xatosi (%d-bayt atrofida)", syntaxErr.Offset)
		case errors.As(err, &typeErr):
			return fmt.Errorf("%q maydoni noto'g'ri turda", typeErr.Field)
		case errors.As(err, &maxErr):
			return fmt.Errorf("so'rov tanasi %d baytdan oshmasligi kerak", maxErr.Limit)
		case errors.Is(err, io.EOF): // tana umuman bo'sh
			return errors.New("so'rov tanasi bo'sh")
		default: // qolgan holatlar (masalan noma'lum maydon) — json paketining o'z xabari yetarli
			return err
		}
	}

	// Tanada BIRDAN ORTIQ JSON qiymat bo'lmasligi kerak: {"a":1}{"b":2} — rad etamiz.
	// Ikkinchi Decode io.EOF qaytarsa — boshqa hech narsa yo'q, hammasi joyida.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("tanada faqat bitta JSON obyekt bo'lishi kerak")
	}
	return nil
}
