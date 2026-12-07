// Package httpapi — URL Shortener'ning HTTP qatlami.
//
// Endpoint'lar:
//
//	GET  /                   — oddiy veb-sahifa (embed qilingan index.html)
//	POST /api/links          — qisqartirish: {"url": "...", "code": "ixtiyoriy", "ttl_seconds": 0}
//	GET  /api/links/{code}   — statistika (bosishlar soni)
//	GET  /{code}             — redirect asl manzilga (302)
//	GET  /healthz            — server tirikmi
package httpapi

import (
	"context"       // service interfeysi
	_ "embed"       // //go:embed uchun SHART. "_" — blank import: paket nomini ishlatmaymiz, faqat ulanishi kerak
	"encoding/json" // JSON
	"errors"        // errors.Is/As
	"log/slog"      // log
	"net/http"      // HTTP
	"time"          // time.Duration

	"day-40/internal/shortener" // domain va service
)

//go:embed static/index.html
var indexHTML []byte // bitta fayl — []byte sifatida (Kun 38)

// Service — handler'ga kerak bo'lgan imkoniyatlar.
type Service interface {
	Shorten(ctx context.Context, in shortener.ShortenInput) (shortener.Link, error)
	Resolve(ctx context.Context, code string) (shortener.Link, error)
	Stats(ctx context.Context, code string) (shortener.Link, error)
}

// Handler — HTTP qatlami.
type Handler struct {
	svc     Service
	baseURL string // "http://localhost:8080" — qisqa havola yasash uchun
	logger  *slog.Logger
}

// New — handler yaratadi.
func New(svc Service, baseURL string, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, baseURL: baseURL, logger: logger}
}

// Routes — marshrutlar + middleware zanjiri.
func (h *Handler) Routes(limiter Allower) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.index)
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /api/links/{code}", h.stats)
	mux.HandleFunc("GET /{code}", h.redirect) // eng umumiy naqsh — Go eng ANIQ mos keladiganini tanlaydi

	// POST'ga alohida rate limit: yangi havola yaratish — "qimmat" va spam uchun qulay amal.
	mux.Handle("POST /api/links", RateLimit(limiter)(http.HandlerFunc(h.shorten)))

	return Chain(mux,
		RequestID,           // 1. har so'rovga ID
		Logger(h.logger),    // 2. log (ID bilan)
		Recoverer(h.logger), // 3. panic'dan himoya
	)
}

// ---------------- DTO ----------------

// shortenRequest — POST /api/links tanasi.
type shortenRequest struct {
	URL        string `json:"url"`
	Code       string `json:"code"`
	TTLSeconds int64  `json:"ttl_seconds"`
}

// linkResponse — havola haqida javob.
type linkResponse struct {
	Code      string     `json:"code"`
	ShortURL  string     `json:"short_url"`
	URL       string     `json:"url"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"` // pointer + omitempty: muddatsiz bo'lsa JSON'da umuman chiqmaydi
	Clicks    int64      `json:"clicks"`
}

// toResponse — domain => DTO.
func (h *Handler) toResponse(l shortener.Link) linkResponse {
	resp := linkResponse{Code: l.Code, ShortURL: h.baseURL + "/" + l.Code, URL: l.URL, CreatedAt: l.CreatedAt, Clicks: l.Clicks}
	if !l.ExpiresAt.IsZero() {
		exp := l.ExpiresAt // nusxa — tsikl/o'zgaruvchi manziliga pointer berish xavfini oldini olish odati
		resp.ExpiresAt = &exp
	}
	return resp
}

// ---------------- Handler'lar ----------------

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(indexHTML)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// shorten — POST /api/links
func (h *Handler) shorten(w http.ResponseWriter, r *http.Request) {
	var req shortenRequest
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10) // 8 KB
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "JSON noto'g'ri: "+err.Error(), "")
		return
	}

	link, err := h.svc.Shorten(r.Context(), shortener.ShortenInput{
		URL:  req.URL,
		Code: req.Code,
		TTL:  time.Duration(req.TTLSeconds) * time.Second, // soniyalar => time.Duration
	})
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/links/"+link.Code)
	writeJSON(w, http.StatusCreated, h.toResponse(link))
}

// stats — GET /api/links/{code}
func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	link, err := h.svc.Stats(r.Context(), r.PathValue("code"))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h.toResponse(link))
}

// redirect — GET /{code}
//
// 301 (Moved Permanently) yoki 302 (Found)?
//   - 301 ni brauzer KESHLAYDI: keyingi safar serverga umuman kelmaydi → bosishlarni sanab bo'lmaydi,
//     manzilni o'zgartirib ham bo'lmaydi.
//   - 302 — vaqtinchalik: brauzer har safar so'raydi. Analitika uchun shu kerak.
func (h *Handler) redirect(w http.ResponseWriter, r *http.Request) {
	link, err := h.svc.Resolve(r.Context(), r.PathValue("code"))
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	http.Redirect(w, r, link.URL, http.StatusFound) // Location header + 302
}

// writeServiceError — domain xatolari => HTTP status (bitta joyda).
func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *shortener.ValidationError
	switch {
	case errors.As(err, &vErr):
		writeError(w, http.StatusUnprocessableEntity, vErr.Message, vErr.Field)
	case errors.Is(err, shortener.ErrNotFound):
		writeError(w, http.StatusNotFound, "havola topilmadi", "")
	case errors.Is(err, shortener.ErrExpired):
		writeError(w, http.StatusGone, "havola muddati tugagan", "") // 410 Gone — "bor edi, endi yo'q"
	case errors.Is(err, shortener.ErrCodeTaken):
		writeError(w, http.StatusConflict, "bu kod band", "code")
	default:
		h.logger.Error("ichki xato", "id", RequestIDFrom(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "ichki server xatosi", "")
	}
}

// ---------------- JSON yordamchilar ----------------

type errorResponse struct {
	Error string `json:"error"`
	Field string `json:"field,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg, field string) {
	writeJSON(w, status, errorResponse{Error: msg, Field: field})
}
