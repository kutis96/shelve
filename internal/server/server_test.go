package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHubBroadcast(t *testing.T) {
	h := newHub()
	ch := make(chan string, 16)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()

	h.Broadcast("reload")
	select {
	case msg := <-ch:
		if msg != "reload" {
			t.Fatalf("got %q", msg)
		}
	default:
		t.Fatal("no message delivered to registered client")
	}
}

func TestHubBroadcastUnblocksOnClientGone(t *testing.T) {
	h := newHub()
	ch := make(chan string) // unbuffered, no reader — must not block Broadcast
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()

	done := make(chan struct{})
	go func() { h.Broadcast("reload"); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Broadcast blocked on a dead client")
	}
}

func TestHTMLInjectBeforeBodyClose(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"),
		[]byte("<!DOCTYPE html><html><body><p>hi</p></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(htmlInject(http.FileServer(http.Dir(dir))))
	defer srv.Close()

	res, err := http.Get(srv.URL + "/index.html")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()

	s := string(body)
	if !strings.Contains(s, `EventSource("/__shelve/live")`) {
		t.Fatalf("live-reload script missing:\n%s", s)
	}
	iScript := strings.Index(s, "EventSource")
	iBody := strings.LastIndex(s, "</body>")
	if iScript < 0 || iBody < 0 || iScript > iBody {
		t.Fatalf("script must be injected before </body>:\n%s", s)
	}
}

func TestHTMLInjectLeavesNonHTMLAlone(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(htmlInject(http.FileServer(http.Dir(dir))))
	defer srv.Close()

	res, err := http.Get(srv.URL + "/data.json")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != `{"a":1}` {
		t.Fatalf("non-HTML body modified: %q", body)
	}
}
