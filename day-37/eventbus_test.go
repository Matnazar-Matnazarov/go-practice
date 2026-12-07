package main

import (
	"sync"
	"testing"
)

func TestBus_DeliversToAllSubscribersOfTopic(t *testing.T) {
	bus := NewBus[string]()
	a, _ := bus.Subscribe("news", 1)
	b, _ := bus.Subscribe("news", 1)
	other, _ := bus.Subscribe("sport", 1) // boshqa mavzu — xabar olmasligi kerak

	if n := bus.Publish("news", "salom"); n != 2 {
		t.Fatalf("delivered = %d, want 2", n)
	}
	if got := <-a; got != "salom" { // kanaldan o'qish
		t.Errorf("a = %q", got)
	}
	if got := <-b; got != "salom" {
		t.Errorf("b = %q", got)
	}
	select {
	case msg := <-other:
		t.Errorf("boshqa mavzu obunachisi xabar oldi: %q", msg)
	default: // kanal bo'sh — to'g'ri
	}
}

func TestBus_UnsubscribeClosesChannelAndIsIdempotent(t *testing.T) {
	bus := NewBus[int]()
	ch, unsub := bus.Subscribe("t", 1)

	unsub()
	unsub() // ikkinchi marta — panic bo'lmasligi kerak (sync.Once)

	if _, ok := <-ch; ok { // yopilgan kanaldan o'qish: ok=false
		t.Fatal("kanal yopilishi kerak edi")
	}
	if n := bus.Publish("t", 1); n != 0 {
		t.Errorf("obunadan chiqqandan keyin delivered = %d", n)
	}
}

// TestBus_SlowSubscriberDoesNotBlock — bufer to'lsa Publish KUTMAYDI, xabar tashlanadi va sanaladi.
func TestBus_SlowSubscriberDoesNotBlock(t *testing.T) {
	bus := NewBus[int]()
	_, _ = bus.Subscribe("t", 2) // bufer 2, hech kim o'qimaydi

	for i := range 5 {
		bus.Publish("t", i) // 3-dan boshlab bufer to'la
	}
	if d := bus.Dropped(); d != 3 {
		t.Errorf("dropped = %d, want 3", d)
	}
}

func TestBus_Close(t *testing.T) {
	bus := NewBus[int]()
	ch1, unsub := bus.Subscribe("a", 1)
	ch2, _ := bus.Subscribe("b", 1)

	bus.Close()
	bus.Close() // ikki marta — xavfsiz
	unsub()     // Close'dan keyin unsubscribe — ham xavfsiz

	for _, ch := range []<-chan int{ch1, ch2} {
		if _, ok := <-ch; ok {
			t.Error("Close barcha kanallarni yopishi kerak")
		}
	}
	if n := bus.Publish("a", 1); n != 0 {
		t.Errorf("yopilgan bus: delivered = %d", n)
	}
	late, _ := bus.Subscribe("a", 1) // yopilgandan keyin obuna — darhol yopiq kanal
	if _, ok := <-late; ok {
		t.Error("kech obuna yopiq kanal qaytarishi kerak")
	}
}

// TestBus_ConcurrentPublishUnsubscribe — bir vaqtda nashr va obunadan chiqish.
// Qulf noto'g'ri bo'lsa: "send on closed channel" panic yoki -race xatosi.
func TestBus_ConcurrentPublishUnsubscribe(t *testing.T) {
	bus := NewBus[int]()
	var wg sync.WaitGroup
	for range 50 {
		ch, unsub := bus.Subscribe("t", 4)
		wg.Go(func() {
			for range ch { // kanal yopilguncha o'qiymiz
			}
		})
		wg.Go(unsub) // funksiyaning o'zi — wg.Go uni goroutine'da chaqiradi
		wg.Go(func() {
			for i := range 20 {
				bus.Publish("t", i)
			}
		})
	}
	wg.Wait()
	bus.Close()
}
