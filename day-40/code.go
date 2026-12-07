// Kun 40: YAKUNIY LOYIHA — URL Shortener servis.
//
// 40 kunda o'rganilgan narsalar bitta loyihada:
//
//	Clean Architecture (34)  — internal/shortener (domain+service), internal/store, internal/httpapi
//	Config: flag + env (24,26) — internal/config
//	slog (25)                 — strukturali log
//	Middleware (22)           — request ID, logger, recoverer, rate limit
//	Rate limiting (31)        — internal/ratelimit (token bucket)
//	crypto/rand (35)          — taxmin qilib bo'lmaydigan kodlar
//	embed (38)                — index.html binar ichida
//	Graceful shutdown (27)    — SIGINT/SIGTERM
//	Testing (18, 33)          — har qatlam uchun testlar
//	Docker                    — Dockerfile: bitta kichik image
//
// Ishga tushirish: go run .    yoki    go run . -addr :9090 -rate 2
package main

import (
	"context"   // context
	"errors"    // errors.Is
	"log/slog"  // log
	"net/http"  // server
	"os"        // os.Args, os.Getenv, os.Exit
	"os/signal" // signal.NotifyContext
	"syscall"   // SIGTERM
	"time"      // timeout'lar

	"day-40/internal/config"
	"day-40/internal/httpapi"
	"day-40/internal/ratelimit"
	"day-40/internal/shortener"
	"day-40/internal/store"
)

func main() {
	// JSON log — production'da log yig'uvchi tizimlar (Loki, ELK) uchun qulay.
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// os.Args[1:] — dastur nomisiz argumentlar. os.Getenv — haqiqiy muhit.
	if err := run(os.Args[1:], os.Getenv, logger); err != nil {
		logger.Error("dastur xato bilan to'xtadi", "err", err)
		os.Exit(1)
	}
}

// run — butun dastur. main'dan ajratilgan: argument va muhitni parametr sifatida oladi.
func run(args []string, getenv func(string) string, logger *slog.Logger) error {
	// 1. Sozlamalar.
	cfg, err := config.Load(args, getenv)
	if err != nil {
		return err
	}

	// 2. Qatlamlarni yig'amiz (composition root).
	st := store.NewMemory()
	svc := shortener.NewService(st, shortener.WithMaxTTL(cfg.MaxTTL))
	limiter := ratelimit.New(cfg.RateLimit, cfg.RateBurst, time.Now)
	h := httpapi.New(svc, cfg.BaseURL, logger)

	// 3. Server — timeout'lar bilan (Kun 34).
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           h.Routes(limiter),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError), // net/http ichki xatolari ham slog orqali
	}

	// 4. Signal kutish (Kun 27).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server ishga tushdi", "addr", cfg.Addr, "base_url", cfg.BaseURL, "rate", cfg.RateLimit, "burst", cfg.RateBurst)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("to'xtatish signali olindi")
	}

	// 5. Graceful shutdown.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("server to'xtadi")
	return nil
}
