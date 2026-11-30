// Package watch provides the debounced file-system watcher used by
// `shelve serve` (FR-12).
//
// fsnotify is pure Go — kqueue on macOS, inotify on Linux; both are
// first-class platforms (NFR-4). Bursts of events coalesce into a single
// onChange call ~debounce after the LAST relevant event.
package watch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Watcher watches a directory tree and invokes onChange, debounced.
type Watcher struct {
	fsw      *fsnotify.Watcher
	onChange func()
	debounce time.Duration
	ignores  []string // path prefixes (slash-separated, relative to root)

	mu     sync.Mutex
	dirty  bool
	timer  *time.Timer
	stopped chan struct{}
}

// New watches every directory under root. onChange is called at most once
// per debounce window after the last relevant event. Paths whose
// slash-separated form starts with any ignore prefix are dropped (used to
// keep output directories from triggering rebuild loops).
func New(root string, debounce time.Duration, ignores []string, onChange func()) (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		fsw:       fsw,
		onChange:  onChange,
		debounce:  debounce,
		ignores:   ignores,
		stopped:   make(chan struct{}),
	}

	rootAbs, err := filepath.Abs(root)
	if err != nil {
		fsw.Close()
		return nil, err
	}
	err = filepath.WalkDir(rootAbs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return fsw.Add(p)
		}
		return nil
	})
	if err != nil {
		fsw.Close()
		return nil, err
	}

	go w.loop(rootAbs)
	return w, nil
}

func (w *Watcher) loop(root string) {
	for {
		select {
		case <-w.stopped:
			return
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			w.handle(ev.Name, root)
		case _, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
			// Watcher errors (e.g. a directory vanishing mid-edit) are not
			// fatal for serve; the next event still works.
		}
	}
}

func (w *Watcher) handle(name, root string) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return
	}
	rel, err := filepath.Rel(root, abs)
	if err == nil && rel != "." {
		rel = filepath.ToSlash(rel)
		for _, ig := range w.ignores {
			if strings.HasPrefix(rel, ig) || rel == strings.Trim(ig, "/") {
				return // output dir or other ignored subtree
			}
		}
	}

	// A newly created directory must be added to the watcher itself.
	if st, err := os.Stat(name); err == nil && st.IsDir() {
		_ = w.fsw.Add(name)
	}

	w.mu.Lock()
	w.dirty = true
	if w.timer != nil {
		w.timer.Stop()
	}
	w.timer = time.AfterFunc(w.debounce, func() {
		w.mu.Lock()
		d := w.dirty
		w.dirty = false
		w.timer = nil
		w.mu.Unlock()
		if d {
			w.onChange()
		}
	})
	w.mu.Unlock()
}

// Close stops the watcher and releases OS resources.
func (w *Watcher) Close() error {
	close(w.stopped)
	return w.fsw.Close()
}
