// Bu fayl "test qilinadigan" kodni yozishni ko'rsatadi.
// Asosiy g'oya: kod tashqi narsalarga (email, vaqt, tarmoq) TO'G'RIDAN-TO'G'RI
// bog'lanmasligi kerak. U faqat INTERFEYSlarni biladi. Testda esa biz shu
// interfeyslarning o'rniga o'zimizning "soxta" (mock/stub/fake) turlarimizni beramiz.
package main // Bu fayl ham main paketiga tegishli (code.go bilan bitta paket)

import (
	"errors"  // errors.New — oddiy xato (sentinel error) yaratish uchun
	"fmt"     // fmt.Errorf — xatoga kontekst qo'shib o'rash (%w) uchun
	"strings" // strings.Contains — matn ichida belgi borligini tekshirish uchun
	"time"    // time.Time — vaqt qiymati turi
)

// EmailSender — "email yubora oladigan har qanday narsa" degan shartnoma (kontrakt).
// Go'da interfeys AVTOMATIK bajariladi: qaysi tur Send metodiga ega bo'lsa,
// u EmailSender hisoblanadi. "implements" degan kalit so'z yo'q.
type EmailSender interface {
	// Send — to: kimga, subject: mavzu, body: matn. Muvaffaqiyatsiz bo'lsa error qaytaradi.
	Send(to, subject, body string) error
}

// Clock — "hozirgi vaqtni ayta oladigan narsa".
// Nega kerak? time.Now() ni to'g'ridan-to'g'ri chaqirsak, testda vaqtni
// boshqara olmaymiz (masalan "soat 08:00 bo'lsa nima bo'ladi?" ni tekshirib bo'lmaydi).
type Clock interface {
	Now() time.Time // Now — hozirgi vaqtni qaytaradi
}

// realClock — haqiqiy soat. Maydonlari yo'q, shuning uchun bo'sh struct{}.
// Bo'sh struct xotirada 0 bayt joy egallaydi.
type realClock struct{}

// Now — realClock uchun metod. Qabul qiluvchi (receiver) nomi yozilmagan,
// chunki metod ichida u ishlatilmaydi. Shunchaki time.Now() ni qaytaradi.
func (realClock) Now() time.Time { return time.Now() }

// User — tizimdagi foydalanuvchi.
type User struct {
	Name  string // Name — foydalanuvchi ismi
	Email string // Email — foydalanuvchi email manzili
}

// ErrInvalidEmail — "sentinel error": oldindan e'lon qilingan, nomi bor xato.
// Chaqiruvchi errors.Is(err, ErrInvalidEmail) bilan aynan shu xato ekanini bilib oladi.
var ErrInvalidEmail = errors.New("email noto'g'ri")

// WelcomeService — yangi foydalanuvchiga salomlashuv xatini yuboruvchi servis.
// Maydonlar kichik harf bilan boshlangan => paketdan tashqarida ko'rinmaydi (private).
type WelcomeService struct {
	sender EmailSender // sender — xatni kim yuborishi (interfeys!)
	clock  Clock       // clock — vaqtni kim aytishi (interfeys!)
}

// NewWelcomeService — konstruktor funksiya. Go'da "constructor" kalit so'zi yo'q,
// shuning uchun New... nomli oddiy funksiya yoziladi.
// Bu "Dependency Injection" (bog'liqlikni tashqaridan berish) deyiladi:
// servis o'zi email yuboruvchini yaratmaydi, uni tashqaridan oladi.
func NewWelcomeService(sender EmailSender, clock Clock) *WelcomeService {
	// &WelcomeService{...} — struct yaratib, uning manzilini (pointer) qaytaramiz.
	return &WelcomeService{sender: sender, clock: clock}
}

// Welcome — foydalanuvchiga salomlashuv xatini yuboradi.
// (s *WelcomeService) — pointer receiver: metod asl struct bilan ishlaydi, nusxa bilan emas.
func (s *WelcomeService) Welcome(u User) error {
	// 1-qadam: kiruvchi ma'lumotni tekshiramiz (validatsiya).
	// "@" bo'lmasa — email yaroqsiz deb hisoblaymiz (soddalashtirilgan tekshiruv).
	if !strings.Contains(u.Email, "@") {
		// %q — qiymatni qo'shtirnoq ichida chiqaradi: "abc".
		// %w — asl xatoni "o'raydi" (wrap), keyin errors.Is uni topa oladi.
		return fmt.Errorf("welcome %q: %w", u.Email, ErrInvalidEmail)
	}

	// 2-qadam: vaqtga qarab salomlashuvni tanlaymiz. time.Now() EMAS, s.clock.Now()!
	greeting := greetingFor(s.clock.Now())

	// 3-qadam: xat mavzusi va matnini tayyorlaymiz.
	subject := "Xush kelibsiz!"                      // subject — o'zgarmas mavzu
	body := fmt.Sprintf("%s, %s!", greeting, u.Name) // Sprintf — formatlangan matnni string qilib qaytaradi

	// 4-qadam: xatni yuboramiz. Bu yerda servis kim yuborayotganini bilmaydi:
	// real SMTP serveri ham, testdagi soxta yuboruvchi ham bo'lishi mumkin.
	if err := s.sender.Send(u.Email, subject, body); err != nil {
		// Xatoni yo'qotmaymiz — kontekst qo'shib yuqoriga qaytaramiz.
		return fmt.Errorf("welcome email yuborilmadi: %w", err)
	}

	// Hammasi yaxshi bo'lsa nil (xato yo'q) qaytaramiz.
	return nil
}

// greetingFor — soatga qarab salomlashuv so'zini tanlaydi.
// Bu "sof funksiya" (pure function): bir xil kirish => doim bir xil chiqish.
// Sof funksiyalarni test qilish eng oson.
func greetingFor(t time.Time) string {
	// switch h := t.Hour(); { ... } — avval h ni hisoblaymiz, keyin shartlarni tekshiramiz.
	// switch dan keyin ifoda yo'q => har bir case o'zi bool shart.
	switch h := t.Hour(); {
	case h < 12: // 00:00 — 11:59
		return "Xayrli tong"
	case h < 18: // 12:00 — 17:59
		return "Xayrli kun"
	default: // 18:00 — 23:59
		return "Xayrli kech"
	}
}

// ConsoleSender — "haqiqiy" yuboruvchi o'rniga ekranga chiqaruvchi tur.
// Demo (code.go) da ishlatiladi. U ham EmailSender interfeysini bajaradi.
type ConsoleSender struct{}

// Send — xatni terminalga chiqaradi va doim nil qaytaradi.
func (ConsoleSender) Send(to, subject, body string) error {
	fmt.Printf("📧 Kimga: %s | Mavzu: %s | Matn: %s\n", to, subject, body) // \n — yangi qator
	return nil                                                            // xato yo'q
}

// Kompilyatsiya vaqtidagi tekshiruv (compile-time assertion):
// "ConsoleSender haqiqatan EmailSender ni bajaradimi?"
// Agar Send metodi o'chirilsa yoki nomi o'zgarsa — dastur KOMPILYATSIYA bo'lmaydi.
// _ — "bo'sh identifikator", qiymat hech qayerda saqlanmaydi.
var _ EmailSender = ConsoleSender{}

// Xuddi shunday: realClock Clock interfeysini bajarishini tekshiramiz.
var _ Clock = realClock{}
