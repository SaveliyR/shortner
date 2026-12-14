package storage

import (
	"fmt"
	"sync"
	"testing"
)

func TestSaveAndGet(t *testing.T) {
	m := NewMemory()
	m.Save("abc123", UserURL{ShortURL: "http://localhost:8080/abc123", OriginalURL: "https://example.com/one"}, "user-1")

	got, ok := m.Get("abc123")
	if !ok {
		t.Fatal("Get did not find the saved URL")
	}
	if got != "https://example.com/one" {
		t.Errorf("Get = %q, want %q", got, "https://example.com/one")
	}
}

func TestGetUnknown(t *testing.T) {
	m := NewMemory()
	if _, ok := m.Get("nope"); ok {
		t.Error("Get for a non-existent id must return false")
	}
}

func TestGetUserURLs(t *testing.T) {
	m := NewMemory()
	first := UserURL{ShortURL: "http://localhost:8080/aaa111", OriginalURL: "https://example.com/one"}
	second := UserURL{ShortURL: "http://localhost:8080/bbb222", OriginalURL: "https://example.com/two"}
	m.Save("aaa111", first, "user-1")
	m.Save("bbb222", second, "user-1")

	urls := m.GetUserURLs("user-1")
	if len(urls) != 2 {
		t.Fatalf("len(GetUserURLs) = %d, want 2", len(urls))
	}
	if urls[0] != first || urls[1] != second {
		t.Errorf("GetUserURLs = %v, want [%v %v]", urls, first, second)
	}
}

func TestGetUserURLsEmpty(t *testing.T) {
	m := NewMemory()
	if urls := m.GetUserURLs("unknown-user"); len(urls) != 0 {
		t.Errorf("want an empty list for a new user, got %v", urls)
	}
}

func TestUsersAreIsolated(t *testing.T) {
	m := NewMemory()
	m.Save("aaa111", UserURL{ShortURL: "http://localhost:8080/aaa111", OriginalURL: "https://example.com/one"}, "user-1")

	if urls := m.GetUserURLs("user-2"); len(urls) != 0 {
		t.Errorf("user-2 must have no URLs, got %v", urls)
	}
}

func TestContains(t *testing.T) {
	m := NewMemory()
	m.Save("abc123", UserURL{ShortURL: "http://localhost:8080/abc123", OriginalURL: "https://example.com/one"}, "user-1")

	if !m.Contains("abc123") {
		t.Error("Contains must find the saved id")
	}
	if m.Contains("nope") {
		t.Error("Contains must not find a non-existent id")
	}
}

func TestGetUserURLsReturnsCopy(t *testing.T) {
	m := NewMemory()
	m.Save("abc123", UserURL{ShortURL: "http://localhost:8080/abc123", OriginalURL: "https://example.com/one"}, "user-1")

	urls := m.GetUserURLs("user-1")
	urls[0].OriginalURL = "https://hacked.example"

	again := m.GetUserURLs("user-1")
	if again[0].OriginalURL != "https://example.com/one" {
		t.Error("GetUserURLs must return a copy: modifying the result must not corrupt the storage")
	}
}

func TestConcurrentSave(t *testing.T) {
	// Without the mutex this test fails with a data race under -race.
	m := NewMemory()
	const workers = 50

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("id-%d", i)
			m.Save(id, UserURL{ShortURL: "http://localhost:8080/" + id, OriginalURL: "https://example.com"}, "user-1")
		}(i)
	}
	wg.Wait()

	if urls := m.GetUserURLs("user-1"); len(urls) != workers {
		t.Errorf("len(GetUserURLs) = %d, want %d", len(urls), workers)
	}
}
