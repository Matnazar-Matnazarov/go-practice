// Bu fayl PUB/SUB (Publish/Subscribe — nashr qilish/obuna bo'lish) pattern'ini ko'rsatadi.
//
// G'oya: hodisani YUBORUVCHI (publisher) uni kim QABUL QILISHINI bilmaydi.
// U shunchaki "order.created" mavzusiga (topic) xabar yuboradi. Shu mavzuga obuna bo'lganlar
// (subscriber — email servisi, analitika, ombor...) xabarni oladi.
//
// Foydasi: yangi obunachi qo'shish uchun publisher kodini O'ZGARTIRISH SHART EMAS (loose coupling — bo'sh bog'lanish).
//
//	          ┌──► [email]     (o'z goroutine'si, o'z buferi)
//	Publish ──┼──► [analitika]
//	          └──► [ombor]
package main

import (
	"sync"        // sync.RWMutex, sync.Once
	"sync/atomic" // atomic.Int64 — yo'qolgan xabarlar hisoblagichi
)

// subscription — bitta obuna: kanal va uni bir marta yopish uchun Once.
type subscription[T any] struct {
	ch   chan T    // ch — xabarlar shu kanal orqali obunachiga boradi
	once sync.Once // once — kanalni faqat BIR marta yopish (ikki marta close => panic!)
}

// Bus — generic (umumiy) event bus. T — xabar turi (Kun 12: generics).
// Bus[OrderCreated], Bus[string] — har biri o'z turi bilan, tur xavfsiz (type-safe): interface{} va type assertion kerak emas.
type Bus[T any] struct {
	mu     sync.RWMutex                        // mu — subs va closed ni himoyalaydi
	subs   map[string]map[int]*subscription[T] // subs — topic => (obuna ID => obuna)
	nextID int                                 // nextID — keyingi obuna ID si
	closed bool                                // closed — bus yopilganmi

	dropped atomic.Int64 // dropped — sekin obunachi tufayli tashlab yuborilgan xabarlar soni
}

// NewBus — bo'sh bus yaratadi.
func NewBus[T any]() *Bus[T] {
	// Generic funksiyani chaqirishda tur ko'rsatiladi: NewBus[string]().
	return &Bus[T]{subs: make(map[string]map[int]*subscription[T])}
}

// Subscribe — topic ga obuna bo'ladi.
// Qaytaradi:
//   - <-chan T — FAQAT O'QISH mumkin bo'lgan kanal (obunachi unga yoza olmaydi va uni yopa olmaydi);
//   - func()   — obunani bekor qilish funksiyasi (unsubscribe). Bir necha marta chaqirish xavfsiz.
//
// buffer — kanal sig'imi. Obunachi sekin bo'lsa, xabarlar shu yerda navbatda turadi.
func (b *Bus[T]) Subscribe(topic string, buffer int) (<-chan T, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()

	sub := &subscription[T]{ch: make(chan T, buffer)} // buferli kanal
	if b.closed {                                     // yopilgan bus'ga obuna — darhol yopiq kanal
		close(sub.ch)
		return sub.ch, func() {}
	}

	if b.subs[topic] == nil { // bu topic'ga birinchi obuna — ichki map'ni yaratamiz
		b.subs[topic] = make(map[int]*subscription[T])
	}
	id := b.nextID // shu obunaning ID si
	b.nextID++
	b.subs[topic][id] = sub

	unsubscribe := func() { // closure: topic, id, sub ni "eslab qoladi"
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs[topic], id)             // ro'yxatdan o'chiramiz (yo'q bo'lsa — delete hech narsa qilmaydi)
		sub.once.Do(func() { close(sub.ch) }) // kanalni bir marta yopamiz — obunachining "for range" tsikli tugaydi
	}
	return sub.ch, unsubscribe
}

// Publish — topic'dagi barcha obunachilarga xabar yuboradi va nechta obunachiga YETKAZILGANINI qaytaradi.
//
// MUHIM QAROR: obunachining buferi to'la bo'lsa nima qilamiz?
//   - Kutish (blocking) — bitta sekin obunachi BUTUN tizimni to'xtatadi. ❌
//   - Tashlab yuborish (drop) — xabar yo'qoladi, lekin tizim ishlayveradi. ✅ (biz shuni tanladik + hisoblaymiz)
//
// Xabar YO'QOLMASLIGI shart bo'lsa — job queue (jobqueue.go) yoki Kafka/RabbitMQ/NATS kabi broker ishlatiladi.
func (b *Bus[T]) Publish(topic string, msg T) int {
	// RLock — ko'p publisher bir vaqtda yuborishi mumkin. Lekin Unsubscribe/Close (Lock) shu payt kutadi —
	// shu tufayli YOPILGAN kanalga yozish (panic) hech qachon bo'lmaydi.
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.closed {
		return 0
	}

	delivered := 0
	for _, sub := range b.subs[topic] { // nil map ustida range ham xavfsiz — shunchaki 0 marta aylanadi
		select {
		case sub.ch <- msg: // buferda joy bor — yuborildi
			delivered++
		default: // bufer to'la — kutmaymiz, tashlab yuboramiz
			b.dropped.Add(1)
		}
	}
	return delivered
}

// Dropped — tashlab yuborilgan xabarlar soni (monitoring uchun).
func (b *Bus[T]) Dropped() int64 { return b.dropped.Load() }

// Close — bus'ni yopadi: barcha obunachilar kanallari yopiladi, keyingi Publish'lar e'tiborsiz qoladi.
func (b *Bus[T]) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed { // ikki marta Close — xavfsiz
		return
	}
	b.closed = true
	for _, topicSubs := range b.subs {
		for _, sub := range topicSubs {
			sub.once.Do(func() { close(sub.ch) })
		}
	}
	b.subs = nil // xotirani bo'shatamiz
}
