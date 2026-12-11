//go:build !js

// Package webui provides the web-based user interface for sprout, including
// WebSocket communication, file watching, terminal management, and API endpoints.
//
// File Watcher Shutdown Contract:
//
// The fileWatcher (*fileWatcher) must be stopped via its stop() method when the server
// shuts down. The ReactWebServer.Shutdown() method calls fileWatcher.stop(), which
// cancels the internal context and closes the underlying fsnotify.Watcher. This ensures
// the event loop goroutine exits cleanly. Tests that instantiate a fileWatcher directly
// should call fw.stop() in a defer or t.Cleanup to prevent goroutine leaks.
package webui

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/sprout-foundry/sprout/pkg/events"
)

const (
	fileWatcherDebounceInterval = 2 * time.Second
	// fileWatcherSettle is how long a report waits after the first event, so
	// a write's truncate and content are reported as one change.
	fileWatcherSettle          = 100 * time.Millisecond
	fileWatcherStaleThreshold  = 60 * time.Second
	fileWatcherCleanupInterval = 30 * time.Second
)

// watchEntry holds bookkeeping for a single watched file path.
type watchEntry struct {
	lastSeen    time.Time
	displayPath string // relative path used in event publishing
}

// fileWatcher monitors open files for external changes using fsnotify and
// publishes file_content_changed events via the event bus so the WebUI can
// react immediately (in addition to the 3-second polling fallback).
type fileWatcher struct {
	eventBus  *events.EventBus
	fsWatcher *fsnotify.Watcher
	watches   map[string]watchEntry // canonical (absolute) path → entry
	debounces map[string]time.Time  // path → last event emit time
	pending   map[string]bool       // path → a report is scheduled
	mu        sync.Mutex
	cancel    context.CancelFunc
}

// newFileWatcher creates a file watcher that publishes events to the given bus.
func newFileWatcher(eventBus *events.EventBus) *fileWatcher {
	fw := &fileWatcher{
		eventBus:  eventBus,
		watches:   make(map[string]watchEntry),
		debounces: make(map[string]time.Time),
		pending:   make(map[string]bool),
	}
	return fw
}

// start begins watching for filesystem events. It must be called exactly once.
func (fw *fileWatcher) start(ctx context.Context) {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	if fw.cancel != nil {
		return // already started
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		webuiLogger.Warn("file watcher unavailable; real-time change notifications disabled", slog.Any("err", err))
		return
	}
	fw.fsWatcher = w

	ctx, cancel := context.WithCancel(ctx)
	fw.cancel = cancel

	// Capture channels before starting goroutines to avoid race with stop().
	eventsCh := w.Events
	errorsCh := w.Errors

	// Drain the fsnotify error channel so it doesn't block.
	go func() {
		defer func() {
			if r := recover(); r != nil {
				webuiLogger.Error("file watcher error drain panicked", slog.Any("panic", r))
			}
		}()
		for err := range errorsCh {
			webuiLogger.Error("file watcher reported an error", slog.Any("err", err))
		}
	}()

	go fw.eventLoopWith(ctx, eventsCh)
	go fw.cleanupLoop(ctx)
}

// watch registers a file path for monitoring. Each call refreshes the
// registration timestamp; paths not re-registered within staleThreshold are
// automatically removed by the cleanup loop. The canonicalPath is used for
// fsnotify operations and map lookups; displayPath is used in published
// event data (typically the relative path the frontend uses).
func (fw *fileWatcher) watch(canonicalPath, displayPath string) {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	if fw.fsWatcher == nil {
		return
	}

	now := time.Now()
	_, alreadyWatched := fw.watches[canonicalPath]
	fw.watches[canonicalPath] = watchEntry{lastSeen: now, displayPath: displayPath}

	if !alreadyWatched {
		if err := fw.fsWatcher.Add(canonicalPath); err != nil {
			webuiLogger.Error("file watch registration failed", slog.String("path", canonicalPath), slog.Any("err", err))
		}
	}
}

// stop shuts down the watcher and releases all resources.
func (fw *fileWatcher) stop() {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	if fw.cancel != nil {
		fw.cancel()
		fw.cancel = nil
	}

	if fw.fsWatcher != nil {
		_ = fw.fsWatcher.Close()
		fw.fsWatcher = nil
	}
}

// watchedCount returns the number of currently registered watch paths.
func (fw *fileWatcher) watchedCount() int {
	fw.mu.Lock()
	defer fw.mu.Unlock()
	return len(fw.watches)
}

// eventLoopWith reads fsnotify events, deduplicates them, and publishes
// file_content_changed events via the event bus.
// The events channel is passed directly to avoid a race with stop() setting fw.fsWatcher = nil.
func (fw *fileWatcher) eventLoopWith(ctx context.Context, eventsCh <-chan fsnotify.Event) {

	for {
		select {
		case <-ctx.Done():
			return
		case fse, ok := <-eventsCh:
			if !ok {
				return
			}

			// We only care about meaningful change events.
			if fse.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Rename|fsnotify.Remove) == 0 {
				continue
			}

			fw.handleFileEvent(fse)
		}
	}
}

// handleFileEvent schedules a report of the file's state. The report reads
// the file when it runs, a moment after the first event, so a burst (a write
// is a truncate and then the content) is reported once, as it ends up; the
// next report waits until fileWatcherDebounceInterval after the last one
// rather than being dropped, so the final state is always published.
func (fw *fileWatcher) handleFileEvent(fse fsnotify.Event) {
	path := fse.Name

	fw.mu.Lock()
	if fw.pending[path] {
		fw.mu.Unlock()
		return
	}
	delay := fileWatcherSettle
	if last, ok := fw.debounces[path]; ok {
		if wait := fileWatcherDebounceInterval - time.Since(last); wait > delay {
			delay = wait
		}
	}
	fw.pending[path] = true
	fw.mu.Unlock()

	time.AfterFunc(delay, func() { fw.report(path) })
}

// report publishes the file's current state.
func (fw *fileWatcher) report(path string) {
	fw.mu.Lock()
	delete(fw.pending, path)
	fw.debounces[path] = time.Now()
	entry, exists := fw.watches[path]
	fw.mu.Unlock()

	// Use the display path (relative) for event data if available.
	publishPath := path
	if exists && entry.displayPath != "" {
		publishPath = entry.displayPath
	}

	info, err := os.Stat(path)
	if err != nil {
		// Removed, or inaccessible: reported as deleted.
		data := events.FileContentChangedEvent(publishPath, 0, 0)
		data["deleted"] = true
		fw.eventBus.Publish(events.EventTypeFileContentChanged, data)
		return
	}

	if info.IsDir() {
		return
	}

	fw.eventBus.Publish(events.EventTypeFileContentChanged,
		events.FileContentChangedEvent(publishPath, info.ModTime().Unix(), info.Size()))
}

// cleanupLoop periodically removes fsnotify watches for paths that have not
// been refreshed (via watch()) within staleThreshold.
func (fw *fileWatcher) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(fileWatcherCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fw.cleanup()
		}
	}
}

// cleanup removes stale watches from the fsnotify watcher and the watches map.
func (fw *fileWatcher) cleanup() {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	if fw.fsWatcher == nil {
		return
	}

	now := time.Now()
	for path, entry := range fw.watches {
		if now.Sub(entry.lastSeen) > fileWatcherStaleThreshold {
			if err := fw.fsWatcher.Remove(path); err != nil {
				webuiLogger.Error("file watch removal failed", slog.String("path", path), slog.Any("err", err))
			}
			delete(fw.watches, path)
			delete(fw.debounces, path)
		}
	}
}
