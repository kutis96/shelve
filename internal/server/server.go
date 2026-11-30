// Package server implements `shelve serve`: HTTP serving of the built site
// plus a file watcher that triggers rebuilds (FR-12).
//
// Design: build to disk (the out dir), serve that directory with
// http.FileServer, and inject a small live-reload script into HTML
// responses. Serving from disk keeps `shelve build` and `shelve serve` on
// the exact same code path. Rebuilds are single-flight and coalesced; a
// failed rebuild keeps serving the last good output (Jekyll-serve-like).
package server

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kutis96/shelve/internal/pipeline"
	"github.com/kutis96/shelve/internal/watch"
)

const debounce = 150 * time.Millisecond // docs/architecture.md §Key decisions

// Serve builds the site once, serves outDir on addr (e.g. ":4000"), and
// rebuilds on source changes with live-reload push to connected browsers.
func Serve(source, outDir, addr string) error {
	start := time.Now()
	if err := pipeline.Build(source, outDir); err != nil {
		return fmt.Errorf("initial build: %w", err)
	}
	log.Printf("shelve: built in %s — serving http://localhost%s (Ctrl-C to stop)",
		time.Since(start).Round(time.Millisecond), hostPort(addr))

	hub := newHub()
	dirty := make(chan struct{}, 1) // coalescing signal; single-flight worker below

	go func() {
		for range dirty {
			start := time.Now()
			if err := pipeline.Build(source, outDir); err != nil {
				log.Printf("shelve: rebuild failed (serving last good output): %v", err)
				continue
			}
			hub.Broadcast("reload")
			log.Printf("shelve: rebuilt in %s", time.Since(start).Round(time.Millisecond))
		}
	}()

	ignores := []string{".git"}
	if rel, err := filepath.Rel(source, outDir); err == nil && !strings.HasPrefix(rel, "..") {
		ignores = append(ignores, filepath.ToSlash(rel)+"/", "_site/")
	} else {
		ignores = append(ignores, "_site/")
	}
	w, err := watch.New(source, debounce, ignores, func() {
		select {
		case dirty <- struct{}{}:
		default: // rebuild already queued — coalesce
		}
	})
	if err != nil {
		return fmt.Errorf("watching %s: %w", source, err)
	}

	mux := http.NewServeMux()
	mux.Handle("/__shelve/live", hub.handler())
	mux.Handle("/", htmlInject(http.FileServer(http.Dir(outDir))))

	srv := &http.Server{Addr: addr, Handler: mux}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	select {
	case err := <-errCh:
		w.Close()
		return err
	case <-stop:
		log.Println("shelve: shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
		w.Close()
		return nil
	}
}

func hostPort(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return addr
	}
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return ":" + addr
	}
	return addr[i:]
}

// ---------------------------------------------------------------------------
// Live reload (SSE)
// ---------------------------------------------------------------------------

const liveReloadScript = `<script>new EventSource("/__shelve/live").onmessage=function(){location.reload()}</script>`

type hub struct {
	mu      sync.Mutex
	clients map[chan string]struct{}
}

func newHub() *hub { return &hub{clients: map[chan string]struct{}{}} }

// Broadcast sends msg to every connected client (non-blocking).
func (h *hub) Broadcast(msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c <- msg:
		default: // slow/dead client — EventSource will reconnect
		}
	}
}

func (h *hub) handler() http.Handler {
	return http.HandlerFunc(func(wr http.ResponseWriter, r *http.Request) {
		fl, ok := wr.(http.Flusher)
		if !ok {
			http.Error(wr, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		wr.Header().Set("Content-Type", "text/event-stream")
		wr.Header().Set("Cache-Control", "no-cache")
		wr.Header().Set("X-Accel-Buffering", "no")
		fmt.Fprint(wr, "retry: 2000\n\n") // reconnect policy for the browser
		fl.Flush()

		ch := make(chan string, 16)
		h.mu.Lock()
		h.clients[ch] = struct{}{}
		h.mu.Unlock()
		defer func() {
			h.mu.Lock()
			delete(h.clients, ch)
			h.mu.Unlock()
		}()

		for {
			select {
			case <-r.Context().Done():
				return
			case msg := <-ch:
				fmt.Fprintf(wr, "data: %s\n\n", msg)
				fl.Flush()
			}
		}
	})
}

// ---------------------------------------------------------------------------
// HTML injection (response-level only — disk output stays clean)
// ---------------------------------------------------------------------------

type bufferedResponse struct {
	http.ResponseWriter
	status int
	buf    strings.Builder
}

func (b *bufferedResponse) WriteHeader(code int) { b.status = code }
func (b *bufferedResponse) Write(p []byte) (int, error) { return b.buf.Write(p) }

// htmlInject wraps a handler and appends the live-reload script to HTML
// responses (before </body> when present). Non-HTML passes through.
func htmlInject(next http.Handler) http.Handler {
	return http.HandlerFunc(func(wr http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(wr, r)
			return
		}
		b := &bufferedResponse{ResponseWriter: wr, status: 200}
		next.ServeHTTP(b, r)

		ct := b.ResponseWriter.Header().Get("Content-Type")
		if b.status != http.StatusOK || !strings.HasPrefix(ct, "text/html") {
			b.ResponseWriter.WriteHeader(b.status)
			io.Copy(wr, strings.NewReader(b.buf.String()))
			return
		}
		body := b.buf.String()
		if i := strings.LastIndex(strings.ToLower(body), "</body>"); i >= 0 {
			body = body[:i] + liveReloadScript + "\n" + body[i:]
		} else {
			body += "\n" + liveReloadScript
		}
		// FileServer pre-sets Content-Length for known-size files; the body is
		// now longer, so drop it (headers are uncommitted — we buffered).
		b.ResponseWriter.Header().Del("Content-Length")
		b.ResponseWriter.WriteHeader(b.status)
		io.Copy(wr, strings.NewReader(body))
	})
}
