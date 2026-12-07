// Kun 34: Clean Architecture — REST API ni qatlamlarga ajratish.
//
// Bu fayl — "composition root" (yig'ish nuqtasi): barcha qatlamlar FAQAT shu yerda bir-biriga ulanadi.
//
//	HTTP so'rov → httpapi (handler) → service (biznes mantiq) → repository (saqlash)
//	                                      ↘        domain (entity, qoidalar)        ↙
//
// Ishga tushirish: go run .     Keyin: curl localhost:8080/books
package main

import (
	"context"   // context.WithTimeout — shutdown uchun vaqt chegarasi
	"errors"    // errors.Is — http.ErrServerClosed ni tekshirish
	"log/slog"  // strukturali logger
	"net/http"  // http.Server
	"os"        // os.Getenv, os.Stdout, os.Exit
	"os/signal" // signal.NotifyContext — Ctrl+C ni ushlash
	"syscall"   // syscall.SIGTERM — Docker/Kubernetes to'xtatish signali
	"time"      // time.Second, time.Now

	"day-34/internal/httpapi"    // transport qatlami
	"day-34/internal/repository" // saqlash qatlami
	"day-34/internal/service"    // biznes mantiq qatlami
)

func main() {
	// run() dan xato qaytsa — loglab, 1 kodi bilan chiqamiz. main'ni qisqa saqlash — yaxshi odat:
	// run() ni testdan ham chaqirish mumkin, os.Exit esa faqat bitta joyda.
	if err := run(); err != nil {
		slog.Error("dastur xato bilan to'xtadi", "err", err)
		os.Exit(1) // 0 — muvaffaqiyat, 0 dan boshqa — xato (shell va Docker shunga qaraydi)
	}
}

func run() error {
	// 1. Logger — matn formatida stdout ga.
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// 2. Qatlamlarni pastdan yuqoriga yig'amiz (Dependency Injection — qo'lda, framework'siz).
	repo := repository.NewMemoryBookRepository()  // eng pastki qatlam
	svc := service.NewBookService(repo, time.Now) // repo ni service'ga beramiz; time.Now — funksiyaning O'ZI (qavslarsiz!)
	h := httpapi.New(svc, logger)                 // service'ni handler'ga beramiz

	// 3. Demo uchun boshlang'ich ma'lumotlar (seed).
	seed := []service.BookInput{
		{Title: "O'tkan kunlar", Author: "Abdulla Qodiriy", Year: 1926},
		{Title: "Mehrobdan chayon", Author: "Abdulla Qodiriy", Year: 1929},
		{Title: "The Go Programming Language", Author: "Alan Donovan", Year: 2015},
	}
	for _, in := range seed {
		if _, err := svc.Create(context.Background(), in); err != nil { // context.Background() — "bo'sh", hech qachon bekor bo'lmaydigan context
			return err
		}
	}

	// 4. Port — muhit o'zgaruvchisidan (12-factor, Kun 26). Berilmasa 8080.
	addr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		addr = ":" + p
	}

	// 5. http.Server ni QO'LDA sozlaymiz. http.ListenAndServe(addr, h) da timeout'lar YO'Q — production'da xavfli!
	srv := &http.Server{
		Addr:              addr,             // qaysi portda tinglash
		Handler:           h.Routes(),       // barcha marshrutlar + middleware
		ReadHeaderTimeout: 5 * time.Second,  // header'larni o'qish chegarasi (Slowloris hujumidan himoya)
		ReadTimeout:       10 * time.Second, // butun so'rovni o'qish chegarasi
		WriteTimeout:      10 * time.Second, // javob yozish chegarasi
		IdleTimeout:       60 * time.Second, // keep-alive ulanish qancha "bo'sh" turishi mumkin
	}

	// 6. Ctrl+C (SIGINT) yoki SIGTERM kelsa — ctx bekor qilinadi (Kun 27).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop() // signal kuzatishni to'xtatish

	// 7. Serverni ALOHIDA goroutine'da ishga tushiramiz, chunki ListenAndServe bloklaydi (qaytmaydi).
	errCh := make(chan error, 1) // buferli kanal: goroutine kimdir o'qishini kutib qolmasin
	go func() {
		logger.Info("server ishga tushdi", "addr", addr)
		// Shutdown chaqirilganda ListenAndServe http.ErrServerClosed qaytaradi — bu XATO EMAS.
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err // haqiqiy xato (masalan port band) — main'ga yuboramiz
		}
		close(errCh) // kanalni yopamiz: o'quvchi nil oladi
	}()

	// 8. Ikki hodisadan birini kutamiz: signal yoki server xatosi.
	select {
	case err := <-errCh: // server o'zi yiqildi
		return err
	case <-ctx.Done(): // Ctrl+C bosildi
		logger.Info("to'xtatish signali olindi")
	}

	// 9. Graceful shutdown: yangi so'rovlarni qabul qilmaymiz, joriylarini 5 soniya kutamiz.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("server to'xtadi")
	return nil
}
