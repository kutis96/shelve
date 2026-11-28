// Package watch provides the debounced file-system watcher used by
// `shelve serve`.
//
// Planned: fsnotify (pure Go — kqueue on macOS, inotify on Linux; both are
// first-class platforms per docs/requirements.md §NFR-4), coalescing
// bursts of events into one rebuild ~150 ms after the last event.
package watch
