// Kun 37: Event-Driven arxitektura — Pub/Sub event bus va Background Job Queue.
//
// Ssenariy (onlayn do'kon):
//  1. Buyurtma yaratiladi → "order.created" hodisasi bus'ga nashr qilinadi.
//  2. Obunachilar: (a) analitika — sanaydi, (b) bildirishnoma — email va chek vazifalarini navbatga qo'yadi.
//  3. Fon worker'lari vazifalarni bajaradi: xato bo'lsa qayta urinadi, umuman bo'lmasa DLQ ga.
//  4. Dastur yumshoq (graceful) to'xtaydi.
//
// Ishga tushirish: go run .        Testlar: go test -v -race ./...
package main

import (
	"context"     // context
	"errors"      // errors.New
	"fmt"         // chiqarish
	"log/slog"    // log
	"os"          // os.Stdout
	"sync"        // sync.WaitGroup
	"sync/atomic" // atomic.Int32
	"time"        // time
)

// OrderCreated — hodisa (event). Hodisa nomi O'TGAN zamonda: "nima bo'ldi" (OrderCreated, PaymentReceived).
type OrderCreated struct {
	OrderID  int     // buyurtma raqami
	Customer string  // mijoz emaili
	Total    float64 // summa
}

func main() {
	// Log darajasi Info: Debug xabarlari ko'rinmaydi. Vaqtni olib tashlaymiz — chiqish qisqaroq bo'lsin.
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr { // har bir atributni o'zgartirish imkoniyati
			if a.Key == slog.TimeKey { // "time" atributi bo'lsa
				return slog.Attr{} // bo'sh Attr — log'dan olib tashlanadi
			}
			return a
		},
	}))

	// ===== 1. Job queue =====
	queue := NewQueue(QueueConfig{Workers: 3, Buffer: 100, MaxAttempts: 3, Backoff: 50 * time.Millisecond}, logger)

	var emailCalls atomic.Int32 // email handler necha marta chaqirildi (har xil goroutine'lardan — atomic)
	queue.Register("send_email", func(ctx context.Context, job Job) error {
		// Simulyatsiya: har 3-chaqiruv "SMTP vaqtinchalik xatosi" bilan tugaydi — retry'ni ko'rish uchun.
		if emailCalls.Add(1)%3 == 0 {
			return errors.New("SMTP: 421 vaqtinchalik xato")
		}
		time.Sleep(20 * time.Millisecond) // "email yuborilyapti"
		return nil
	})
	queue.Register("generate_invoice", func(ctx context.Context, job Job) error {
		if job.Payload == "order-3" { // ataylab buzuq vazifa — panic recover qilinishini ko'ramiz
			var m map[string]int
			m["boom"] = 1 // nil map'ga yozish => PANIC
		}
		time.Sleep(30 * time.Millisecond) // "PDF yaratilyapti"
		return nil
	})

	workerCtx, stopWorkers := context.WithCancel(context.Background()) // keskin to'xtatish uchun (zaxira)
	defer stopWorkers()
	queue.Start(workerCtx)

	// ===== 2. Event bus =====
	bus := NewBus[OrderCreated]() // generic: faqat OrderCreated yuborish mumkin — kompilyator tekshiradi

	analyticsCh, unsubAnalytics := bus.Subscribe("order.created", 10)
	notifyCh, unsubNotify := bus.Subscribe("order.created", 10)
	defer unsubAnalytics() // defer — tartib teskari: avval unsubNotify, keyin unsubAnalytics
	defer unsubNotify()

	var subsWG sync.WaitGroup // obunachi goroutine'lari tugashini kutish uchun

	// Obunachi A: analitika — umumiy summani hisoblaydi.
	var revenue float64 // faqat shu goroutine yozadi, wg.Wait dan keyin main o'qiydi — data race yo'q
	subsWG.Go(func() {
		for ev := range analyticsCh { // kanal yopilguncha (unsubscribe yoki bus.Close)
			revenue += ev.Total
		}
	})

	// Obunachi B: bildirishnoma — har buyurtma uchun 2 ta fon vazifasi.
	subsWG.Go(func() {
		for ev := range notifyCh {
			// Handler uzoq ish qilmaydi — faqat navbatga qo'yadi. Haqiqiy ish worker'larda.
			_, _ = queue.Enqueue(context.Background(), Job{Type: "send_email", Payload: ev.Customer})
			_, _ = queue.Enqueue(context.Background(), Job{Type: "generate_invoice", Payload: fmt.Sprintf("order-%d", ev.OrderID)})
		}
	})

	// ===== 3. Buyurtmalar keladi =====
	fmt.Println("=== Buyurtmalar nashr qilinmoqda ===")
	for i := 1; i <= 5; i++ {
		n := bus.Publish("order.created", OrderCreated{OrderID: i, Customer: fmt.Sprintf("mijoz%d@shop.uz", i), Total: float64(i) * 10})
		fmt.Printf("buyurtma #%d → %d obunachiga yetkazildi\n", i, n)
	}
	fmt.Println("boshqa mavzu (hech kim obuna emas):", bus.Publish("order.cancelled", OrderCreated{}))

	// Noma'lum turdagi vazifa — DLQ ga tushishi kerak.
	_, _ = queue.Enqueue(context.Background(), Job{Type: "send_sms", Payload: "+998..."})

	// ===== 4. Yumshoq to'xtatish (tartib MUHIM!) =====
	// a) Bus'ni yopamiz → obunachi kanallari yopiladi → ular for-range'dan chiqadi.
	bus.Close()
	subsWG.Wait() // obunachilar oxirgi vazifalarni navbatga qo'yib bo'lishini kutamiz
	// b) Endi navbatni yopamiz: qolgan vazifalar bajariladi, keyin worker'lar to'xtaydi.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := queue.Shutdown(shutdownCtx); err != nil {
		fmt.Println("shutdown xatosi:", err)
	}

	// ===== 5. Natijalar =====
	processed, retries, dead := queue.Stats()
	fmt.Println("\n=== Natijalar ===")
	fmt.Printf("Analitika: umumiy tushum = %.2f\n", revenue)
	fmt.Printf("Bajarildi: %d, qayta urinishlar: %d, DLQ: %d, bus'da tashlangan: %d\n", processed, retries, dead, bus.Dropped())
	for _, f := range queue.DeadLetters() {
		fmt.Printf("  ☠️  %s (%s): %v [urinishlar: %d]\n", f.Job.ID, f.Job.Type, f.Err, f.Attempts)
	}

	// Yopilgan navbatga qo'shib ko'ramiz.
	_, err := queue.Enqueue(context.Background(), Job{Type: "send_email"})
	fmt.Println("Yopilgandan keyin Enqueue:", err)
}
