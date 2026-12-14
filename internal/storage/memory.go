package storage

import "sync"

type UserURL struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

type Memory struct {
	mu       sync.RWMutex
	urls     map[string]string
	userURLs map[string][]UserURL
}

func NewMemory() *Memory {
	return &Memory{
		urls:     make(map[string]string),
		userURLs: make(map[string][]UserURL),
	}
}

func (m *Memory) Save(shortID string, u UserURL, userID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.urls[shortID] = u.OriginalURL
	m.userURLs[userID] = append(m.userURLs[userID], u)
}

func (m *Memory) Get(shortID string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	originalURL, ok := m.urls[shortID]
	return originalURL, ok
}

func (m *Memory) GetUserURLs(userID string) []UserURL {
	m.mu.RLock()
	defer m.mu.RUnlock()

	src := m.userURLs[userID]
	out := make([]UserURL, len(src))
	copy(out, src)
	return out
}

func (m *Memory) Contains(shortID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	_, ok := m.urls[shortID]
	return ok
}
