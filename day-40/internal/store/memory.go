// Package store — havolalarni saqlash. Hozircha xotirada; ertaga PostgreSQL/Redis bo'lishi mumkin —
// faqat shu paket almashadi (shortener.Store interfeysini bajarsa bo'ldi).
package store

import (
	"context" // ctx.Err()
	"sync"    // sync.RWMutex

	"day-40/internal/shortener" // Link va xatolar
)

// Memory — xotiradagi ombor.
type Memory struct {
	mu    sync.RWMutex
	links map[string]shortener.Link // kod => havola
}

// NewMemory — bo'sh ombor.
func NewMemory() *Memory {
	return &Memory{links: make(map[string]shortener.Link)}
}

// Save — yangi havolani saqlaydi. Kod band bo'lsa — ErrCodeTaken (eskisini BOSIB KETMAYDI).
func (m *Memory) Save(ctx context.Context, l shortener.Link) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.links[l.Code]; exists {
		return shortener.ErrCodeTaken
	}
	m.links[l.Code] = l
	return nil
}

// Get — kod bo'yicha havola.
func (m *Memory) Get(ctx context.Context, code string) (shortener.Link, error) {
	if err := ctx.Err(); err != nil {
		return shortener.Link{}, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, ok := m.links[code]
	if !ok {
		return shortener.Link{}, shortener.ErrNotFound
	}
	return l, nil
}

// IncrementClicks — bosishlar sonini atomik ravishda +1.
// "O'qi → o'zgartir → yoz" butunlay BITTA qulf ichida — aks holda ikki parallel so'rov bitta bosishni "yo'qotishi" mumkin.
func (m *Memory) IncrementClicks(ctx context.Context, code string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.links[code]
	if !ok {
		return shortener.ErrNotFound
	}
	l.Clicks++        // map qiymati — struct NUSXASI; uni o'zgartirib...
	m.links[code] = l // ...qayta yozish kerak. (m.links[code].Clicks++ — kompilyatsiya xatosi!)
	return nil
}
