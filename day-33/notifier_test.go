// Bu faylda TEST DOUBLE (soxta bog'liqlik) turlari ko'rsatilgan:
//   - Stub  — oldindan belgilangan javob qaytaradi (masalan doim xato).
//   - Spy   — o'ziga qilingan chaqiruvlarni yozib oladi, keyin tekshiramiz.
//   - Fake  — soddalashtirilgan, lekin ISHLAYDIGAN implementatsiya (xotiradagi "pochta qutisi").
//   - Fixed clock — vaqtni biz xohlagan qiymatga "muzlatib" qo'yadigan soat.
//
// Fayl nomi _test.go bilan tugaydi => bu kod faqat "go test" da kompilyatsiya qilinadi,
// "go build" / "go run" da dasturga QO'SHILMAYDI.
package main

import (
	"errors"  // errors.New, errors.Is
	"fmt"     // fmt.Sprintf — ism yasash uchun
	"sync"    // sync.Mutex — fake ichida parallel yozishni himoyalash uchun
	"testing" // testing.T — test boshqaruvchisi
	"time"    // time.Date — aniq sana/vaqt yasash uchun
)

// ---------------- Test double'lar ----------------

// stubSender — STUB: doim oldindan berilgan xatoni qaytaradi.
// "Email serveri ishlamay qolsa nima bo'ladi?" degan holatni tekshirish uchun.
type stubSender struct {
	err error // err — Send qaytaradigan xato (nil bo'lsa — muvaffaqiyat)
}

// Send — hech narsa yubormaydi, faqat s.err ni qaytaradi.
func (s stubSender) Send(to, subject, body string) error { return s.err }

// sentMail — spy yozib oladigan bitta xat.
type sentMail struct {
	To, Subject, Body string // bir xil turdagi maydonlarni bitta qatorda e'lon qilish mumkin
}

// spySender — SPY: har bir Send chaqiruvini calls slice'iga yozib boradi.
type spySender struct {
	calls []sentMail // calls — qilingan barcha chaqiruvlar ro'yxati
}

// Send — pointer receiver (*spySender), chunki calls ni O'ZGARTIRAMIZ.
// Qiymat receiver bo'lganda nusxa o'zgarardi va asl spy hech narsani "ko'rmasdi".
func (s *spySender) Send(to, subject, body string) error {
	s.calls = append(s.calls, sentMail{To: to, Subject: subject, Body: body}) // append — slice oxiriga qo'shadi
	return nil                                                                // muvaffaqiyat
}

// fakeOutbox — FAKE: haqiqiy pochta qutisining xotiradagi soddalashtirilgan nusxasi.
// Bir nechta goroutine bir vaqtda yozishi mumkin, shuning uchun Mutex bilan himoyalaymiz.
type fakeOutbox struct {
	mu    sync.Mutex          // mu — "qulf": bir vaqtda faqat bitta goroutine kira oladi
	inbox map[string][]string // inbox — email => shu manzilga kelgan xatlar matnlari
}

// newFakeOutbox — bo'sh map bilan fake yaratadi. nil map ga yozish PANIC beradi, shuning uchun make kerak.
func newFakeOutbox() *fakeOutbox { return &fakeOutbox{inbox: make(map[string][]string)} }

// Send — xatni tegishli "pochta qutisi" ga qo'shadi.
func (f *fakeOutbox) Send(to, subject, body string) error {
	f.mu.Lock()                             // qulfni olamiz
	defer f.mu.Unlock()                     // funksiya tugaganda qulfni qo'yib yuboramiz
	f.inbox[to] = append(f.inbox[to], body) // map dagi slice'ga qo'shamiz
	return nil                              // muvaffaqiyat
}

// count — umumiy xatlar soni (test oxirida tekshirish uchun).
func (f *fakeOutbox) count() int {
	f.mu.Lock()         // o'qishda ham qulf kerak — aks holda "data race"
	defer f.mu.Unlock() // qulfni qaytarish
	n := 0              // n — hisoblagich
	for _, msgs := range f.inbox {
		n += len(msgs) // har bir manzildagi xatlar sonini qo'shamiz
	}
	return n
}

// fixedClock — doim bitta vaqtni qaytaradigan soat.
type fixedClock struct{ t time.Time } // t — "muzlatilgan" vaqt

// Now — har doim f.t ni qaytaradi.
func (f fixedClock) Now() time.Time { return f.t }

// Kompilyatsiya vaqtidagi tekshiruvlar: barcha double'lar interfeyslarni bajaradimi?
var (
	_ EmailSender = stubSender{}      // stub qiymat sifatida
	_ EmailSender = (*spySender)(nil) // spy faqat POINTER sifatida (metod pointer receiver'da)
	_ EmailSender = (*fakeOutbox)(nil)
	_ Clock       = fixedClock{}
)

// at — berilgan soatdagi vaqtni yasaydigan yordamchi funksiya.
func at(hour int) time.Time {
	// time.Date(yil, oy, kun, soat, daqiqa, soniya, nanosoniya, joylashuv)
	return time.Date(2026, time.December, 7, hour, 0, 0, 0, time.UTC)
}

// mustWelcome — test YORDAMCHISI: Welcome ni chaqiradi, xato bo'lsa testni to'xtatadi.
func mustWelcome(t *testing.T, svc *WelcomeService, u User) {
	t.Helper() // xato bo'lsa, Go shu qatorni emas, mustWelcome ni CHAQIRGAN qatorni ko'rsatadi
	if err := svc.Welcome(u); err != nil {
		t.Fatalf("Welcome(%+v): kutilmagan xato: %v", u, err) // %+v — struct maydon nomlari bilan
	}
}

// ---------------- Testlar ----------------

// TestWelcome_SendsGreeting — SPY yordamida: xat to'g'ri manzil va matn bilan yuborildimi?
func TestWelcome_SendsGreeting(t *testing.T) {
	spy := &spySender{}                                 // bo'sh spy
	svc := NewWelcomeService(spy, fixedClock{t: at(9)}) // soat 09:00 — "tong"

	err := svc.Welcome(User{Name: "Ali", Email: "ali@example.com"}) // test qilinayotgan harakat
	if err != nil {
		t.Fatalf("kutilmagan xato: %v", err) // Fatalf — xato yozadi va testni DARHOL to'xtatadi
	}

	if len(spy.calls) != 1 { // aynan 1 marta chaqirilganmi?
		t.Fatalf("Send %d marta chaqirildi, 1 kutilgan edi", len(spy.calls))
	}

	got := spy.calls[0]                                                                           // birinchi (va yagona) chaqiruv
	want := sentMail{To: "ali@example.com", Subject: "Xush kelibsiz!", Body: "Xayrli tong, Ali!"} // kutilgan natija
	if got != want {                                                                              // struct'larni == bilan solishtirish mumkin (barcha maydonlar solishtiriladigan bo'lsa)
		t.Errorf("got %+v, want %+v", got, want) // %+v — struct'ni maydon nomlari bilan chiqaradi
	}
}

// TestWelcome_GreetingByHour — TABLE-DRIVEN test + t.Parallel.
func TestWelcome_GreetingByHour(t *testing.T) {
	t.Parallel() // bu test boshqa Parallel testlar bilan bir vaqtda ishlashi mumkin

	// Anonim struct'lar slice'i: har bir element — bitta test holati.
	tests := []struct {
		name string // holat nomi (t.Run uchun)
		hour int    // kirish: soat
		want string // kutilgan matn
	}{
		{"yarim tun", 0, "Xayrli tong, Ali!"},
		{"tong chegarasi", 11, "Xayrli tong, Ali!"},
		{"tush", 12, "Xayrli kun, Ali!"},
		{"kun chegarasi", 17, "Xayrli kun, Ali!"},
		{"kechqurun", 18, "Xayrli kech, Ali!"},
		{"tun", 23, "Xayrli kech, Ali!"},
	}

	for _, tc := range tests { // Go 1.22+ da tc har aylanishda YANGI o'zgaruvchi — parallel subtestlar uchun xavfsiz
		t.Run(tc.name, func(t *testing.T) { // t.Run — subtest: alohida nom, alohida natija
			t.Parallel() // subtestlar ham bir-biri bilan parallel ishlaydi

			spy := &spySender{}                                       // har subtestga o'zining spy'i (umumiy holat yo'q!)
			svc := NewWelcomeService(spy, fixedClock{t: at(tc.hour)}) // vaqtni "muzlatamiz"

			mustWelcome(t, svc, User{Name: "Ali", Email: "a@b.uz"}) // yordamchi orqali chaqiramiz
			if got := spy.calls[0].Body; got != tc.want {           // if ichida o'zgaruvchi e'lon qilish
				t.Errorf("soat %d: got %q, want %q", tc.hour, got, tc.want)
			}
		})
	}
}

// TestWelcome_InvalidEmail — xato yo'li: email yaroqsiz bo'lsa Send umuman CHAQIRILMASLIGI kerak.
func TestWelcome_InvalidEmail(t *testing.T) {
	spy := &spySender{}
	svc := NewWelcomeService(spy, fixedClock{t: at(10)})

	err := svc.Welcome(User{Name: "Vali", Email: "bad-email"}) // "@" yo'q

	if !errors.Is(err, ErrInvalidEmail) { // errors.Is — o'ralgan xatolar zanjirida qidiradi
		t.Fatalf("ErrInvalidEmail kutilgan edi, keldi: %v", err)
	}
	if len(spy.calls) != 0 { // yaroqsiz email bilan xat yuborilmasligi shart
		t.Errorf("Send chaqirilmasligi kerak edi, lekin %d marta chaqirildi", len(spy.calls))
	}
}

// TestWelcome_SenderFails — STUB yordamida: yuboruvchi xato bersa, servis uni yo'qotmasdan qaytaradimi?
func TestWelcome_SenderFails(t *testing.T) {
	errSMTP := errors.New("smtp: ulanish rad etildi")                         // soxta tashqi xato
	svc := NewWelcomeService(stubSender{err: errSMTP}, fixedClock{t: at(10)}) // stub doim shu xatoni qaytaradi

	err := svc.Welcome(User{Name: "Ali", Email: "ali@example.com"})

	if !errors.Is(err, errSMTP) { // asl xato %w orqali saqlanib qolganmi?
		t.Fatalf("asl SMTP xatosi saqlanishi kerak edi, keldi: %v", err)
	}
}

// TestWelcome_Concurrent — FAKE + goroutine'lar. "go test -race" bilan ishga tushirsangiz,
// fakeOutbox da Mutex bo'lmaganida race detector xatoni ko'rsatardi.
func TestWelcome_Concurrent(t *testing.T) {
	outbox := newFakeOutbox()
	svc := NewWelcomeService(outbox, fixedClock{t: at(15)})

	const n = 50          // const — o'zgarmas; 50 ta foydalanuvchi
	var wg sync.WaitGroup // wg — barcha goroutine'lar tugashini kutish uchun
	for i := range n {    // Go 1.22+: butun son ustida range — 0, 1, ..., n-1
		wg.Go(func() { // Go 1.25+: wg.Go — Add(1) + go func + Done() ni bitta qadamda bajaradi
			email := fmt.Sprintf("user%d@example.com", i) // har biriga alohida manzil
			if err := svc.Welcome(User{Name: "U", Email: email}); err != nil {
				t.Errorf("goroutine %d: %v", i, err) // Errorf goroutine ichidan chaqirish xavfsiz (Fatalf emas!)
			}
		})
	}
	wg.Wait() // hammasini kutamiz

	if got := outbox.count(); got != n {
		t.Errorf("%d ta xat kutilgan edi, %d ta keldi", n, got)
	}
}

// TestGreetingFor_Boundaries — sof funksiyani to'g'ridan-to'g'ri test qilish (double kerak emas).
func TestGreetingFor_Boundaries(t *testing.T) {
	// map ham table sifatida ishlatilsa bo'ladi: kalit — kirish, qiymat — kutilgan natija.
	// Diqqat: map tartibsiz, shuning uchun testlar har safar boshqa tartibda ishlaydi.
	cases := map[int]string{11: "Xayrli tong", 12: "Xayrli kun", 17: "Xayrli kun", 18: "Xayrli kech"}
	for hour, want := range cases {
		if got := greetingFor(at(hour)); got != want {
			t.Errorf("greetingFor(%02d:00) = %q, want %q", hour, got, want) // %02d — 2 xonali, oldidan 0: "09"
		}
	}
}
