// Bu fayl CIRCUIT BREAKER (avtomatik o'chirgich) pattern'ini ko'rsatadi.
//
// Nomi uydagi elektr "avtomat"idan olingan: qisqa tutashuv bo'lsa, avtomat zanjirni UZADI —
// uy yonib ketmasligi uchun. Biroz vaqtdan keyin uni qayta yoqib ko'rasiz.
//
// Dasturda: tashqi servis butunlay ishlamay qolgan bo'lsa, unga so'rov yuborishda davom etish:
//   - har so'rov timeout'gacha (masalan 10 soniya) osilib qoladi → bizning server ham sekinlashadi;
//   - "yiqilgan" servisga yuk qo'shib, uning tiklanishiga xalaqit beramiz.
//
// Circuit breaker ketma-ket xatolarni sanaydi va chegaraga yetganda so'rovlarni DARHOL rad etadi.
//
// Holatlar (state machine — holatlar mashinasi):
//
//	         N ta ketma-ket xato
//	CLOSED ─────────────────────────► OPEN ◄───────────┐
//	  ▲  (normal: hammasi o'tadi)        │ (hammasi rad)    │ sinov so'rovi
//	  │                                  │ openTimeout      │ muvaffaqiyatsiz
//	  │      sinov so'rovi               ▼ o'tdi            │
//	  └───── muvaffaqiyatli ──────── HALF-OPEN ─────────────┘
//	                                (faqat 1 ta sinov so'rovi)
package main

import (
	"errors" // errors.New
	"sync"   // sync.Mutex — holatni parallel murojaatdan himoyalash
	"time"   // time.Now, time.Since
)

// State — breaker holati. int asosidagi YANGI tur — oddiy int bilan adashtirib bo'lmaydi.
type State int

// iota — const blokida 0 dan boshlab avtomatik oshib boradigan hisoblagich.
const (
	StateClosed   State = iota // 0 — yopiq (normal ishlash, elektr o'tadi)
	StateOpen                  // 1 — ochiq (zanjir uzilgan, so'rovlar rad etiladi)
	StateHalfOpen              // 2 — yarim ochiq (sinov rejimi)
)

// String — fmt.Stringer interfeysi: fmt.Println(state) son o'rniga "closed" deb chiqaradi.
func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

// ErrCircuitOpen — breaker ochiq bo'lgani uchun so'rov umuman yuborilmadi.
var ErrCircuitOpen = errors.New("circuit breaker ochiq: so'rov rad etildi")

// CircuitBreaker — avtomatik o'chirgich.
type CircuitBreaker struct {
	mu sync.Mutex // mu — barcha maydonlarni himoyalaydi (Execute ko'p goroutine'dan chaqiriladi)

	state            State         // state — joriy holat
	failures         int           // failures — CLOSED holatidagi ketma-ket xatolar soni
	threshold        int           // threshold — nechta ketma-ket xatodan keyin OPEN ga o'tish
	openTimeout      time.Duration // openTimeout — OPEN holatida qancha turish (keyin HALF-OPEN)
	openedAt         time.Time     // openedAt — qachon OPEN bo'lgani
	halfOpenInFlight bool          // halfOpenInFlight — HALF-OPEN da sinov so'rovi hozir ketyaptimi?

	onChange func(from, to State) // onChange — holat o'zgarganda chaqiriladi (log/metrika uchun). nil bo'lishi mumkin
}

// NewCircuitBreaker — yangi breaker (CLOSED holatida).
func NewCircuitBreaker(threshold int, openTimeout time.Duration) *CircuitBreaker {
	return &CircuitBreaker{threshold: threshold, openTimeout: openTimeout} // state nol qiymati — StateClosed
}

// OnStateChange — holat o'zgarishini kuzatuvchi funksiyani o'rnatadi.
// ⚠️ f qulf (mutex) USHLANGAN holda chaqiriladi — uning ichidan breaker metodlarini chaqirmang (deadlock!).
func (cb *CircuitBreaker) OnStateChange(f func(from, to State)) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.onChange = f
}

// State — joriy holat. Eslatma: OPEN → HALF-OPEN o'tishi "dangasa" (lazy): keyingi so'rov kelganda bo'ladi.
func (cb *CircuitBreaker) State() State {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// Execute — op ni breaker "nazorati ostida" bajaradi.
// Breaker ochiq bo'lsa — op CHAQIRILMAYDI, darhol ErrCircuitOpen qaytadi.
func (cb *CircuitBreaker) Execute(op func() error) error {
	if err := cb.allow(); err != nil { // 1. ruxsat bormi?
		return err
	}
	err := op()    // 2. ishni bajaramiz. DIQQAT: qulf ushlanmagan — sekin op boshqalarni bloklamaydi
	cb.record(err) // 3. natijani qayd etamiz
	return err
}

// allow — so'rovga ruxsat beriladimi? Kerak bo'lsa OPEN → HALF-OPEN o'tkazadi.
func (cb *CircuitBreaker) allow() error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		return nil // normal holat — o'tkazamiz

	case StateOpen:
		if time.Since(cb.openedAt) < cb.openTimeout { // hali "sovish" vaqti tugamagan
			return ErrCircuitOpen
		}
		cb.setState(StateHalfOpen) // vaqt o'tdi — sinab ko'ramiz
		cb.halfOpenInFlight = true // shu so'rov — sinov so'rovi
		return nil

	case StateHalfOpen:
		if cb.halfOpenInFlight { // sinov so'rovi allaqachon ketgan — boshqalarni kuttiramiz
			return ErrCircuitOpen
		}
		cb.halfOpenInFlight = true
		return nil
	}
	return nil // bu yerga hech qachon kelmaymiz, lekin kompilyator return talab qiladi
}

// record — op natijasini qayd etadi va kerak bo'lsa holatni o'zgartiradi.
func (cb *CircuitBreaker) record(err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err == nil { // MUVAFFAQIYAT
		if cb.state == StateHalfOpen {
			cb.setState(StateClosed) // servis tiklandi — normal rejimga qaytamiz
		}
		cb.failures = 0 // ketma-ket xatolar hisobi nolga
		cb.halfOpenInFlight = false
		return
	}

	// XATO
	switch cb.state {
	case StateClosed:
		cb.failures++                    // yana bitta xato
		if cb.failures >= cb.threshold { // chegaraga yetdik
			cb.trip()
		}
	case StateHalfOpen:
		cb.trip() // sinov muvaffaqiyatsiz — yana OPEN ga, yana kutamiz
	}
}

// trip — zanjirni "uzish": OPEN holatiga o'tish. Qulf chaqiruvchida ushlangan bo'lishi SHART.
func (cb *CircuitBreaker) trip() {
	cb.setState(StateOpen)
	cb.openedAt = time.Now() // qachon ochilganini eslab qolamiz
	cb.failures = 0
	cb.halfOpenInFlight = false
}

// setState — holatni o'zgartiradi va kuzatuvchini xabardor qiladi. Qulf chaqiruvchida ushlangan.
func (cb *CircuitBreaker) setState(to State) {
	from := cb.state
	if from == to { // o'zgarish yo'q
		return
	}
	cb.state = to
	if cb.onChange != nil {
		cb.onChange(from, to)
	}
}
