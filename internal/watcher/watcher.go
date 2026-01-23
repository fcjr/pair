package watcher

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fcjr/pair/internal/config"
	"github.com/fsnotify/fsnotify"
)

type Event struct {
	Path string
	Op   fsnotify.Op
}

type Watcher struct {
	fsWatcher    *fsnotify.Watcher
	rootDir      string
	ignores      []string
	debounceMS   int
	events       chan Event
	done         chan struct{}
	mu           sync.Mutex
	pending      map[string]fsnotify.Op
	debounceStop chan struct{}
}

func New(rootDir string, cfg *config.Config) (*Watcher, error) {
	fsWatcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	w := &Watcher{
		fsWatcher:    fsWatcher,
		rootDir:      rootDir,
		ignores:      cfg.Ignore,
		debounceMS:   cfg.DebounceMS,
		events:       make(chan Event, 100),
		done:         make(chan struct{}),
		pending:      make(map[string]fsnotify.Op),
		debounceStop: make(chan struct{}),
	}

	return w, nil
}

func (w *Watcher) Start() error {
	// Add all directories recursively
	if err := w.addDirRecursive(w.rootDir); err != nil {
		return err
	}

	// Start event processing
	go w.processEvents()
	go w.debounceLoop()

	return nil
}

func (w *Watcher) Events() <-chan Event {
	return w.events
}

func (w *Watcher) Stop() error {
	close(w.done)
	close(w.debounceStop)
	return w.fsWatcher.Close()
}

func (w *Watcher) shouldIgnore(path string) bool {
	relPath, err := filepath.Rel(w.rootDir, path)
	if err != nil {
		relPath = path
	}

	for _, pattern := range w.ignores {
		// Directory pattern (ends with /)
		if strings.HasSuffix(pattern, "/") {
			dir := strings.TrimSuffix(pattern, "/")
			if strings.HasPrefix(relPath, dir+string(filepath.Separator)) ||
				relPath == dir ||
				strings.Contains(relPath, string(filepath.Separator)+dir+string(filepath.Separator)) {
				return true
			}
		}

		// Glob pattern
		if strings.Contains(pattern, "*") {
			matched, _ := filepath.Match(pattern, filepath.Base(path))
			if matched {
				return true
			}
		}

		// Exact match
		if filepath.Base(path) == pattern {
			return true
		}
	}

	return false
}

func (w *Watcher) addDirRecursive(root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors
		}

		if w.shouldIgnore(path) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if info.IsDir() {
			if err := w.fsWatcher.Add(path); err != nil {
				return nil // Skip errors for individual directories
			}
		}

		return nil
	})
}

func (w *Watcher) processEvents() {
	for {
		select {
		case <-w.done:
			return
		case event, ok := <-w.fsWatcher.Events:
			if !ok {
				return
			}

			if w.shouldIgnore(event.Name) {
				continue
			}

			// Handle new directories
			if event.Has(fsnotify.Create) {
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					w.addDirRecursive(event.Name)
				}
			}

			// Skip directories for file change events
			if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
				continue
			}

			// Queue event for debouncing
			w.mu.Lock()
			w.pending[event.Name] = event.Op
			w.mu.Unlock()

		case err, ok := <-w.fsWatcher.Errors:
			if !ok {
				return
			}
			_ = err // Log errors in production
		}
	}
}

func (w *Watcher) debounceLoop() {
	ticker := time.NewTicker(time.Duration(w.debounceMS) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-w.debounceStop:
			return
		case <-ticker.C:
			w.mu.Lock()
			if len(w.pending) > 0 {
				// Flush pending events
				for path, op := range w.pending {
					select {
					case w.events <- Event{Path: path, Op: op}:
					default:
						// Channel full, drop event
					}
				}
				w.pending = make(map[string]fsnotify.Op)
			}
			w.mu.Unlock()
		}
	}
}

func (w *Watcher) IsBinaryFile(path string) bool {
	// Check extension first
	binaryExts := map[string]bool{
		".exe": true, ".dll": true, ".so": true, ".dylib": true,
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true, ".ico": true,
		".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
		".zip": true, ".tar": true, ".gz": true, ".rar": true, ".7z": true,
		".mp3": true, ".mp4": true, ".wav": true, ".avi": true, ".mov": true,
		".ttf": true, ".otf": true, ".woff": true, ".woff2": true,
		".sqlite": true, ".db": true,
	}

	ext := strings.ToLower(filepath.Ext(path))
	if binaryExts[ext] {
		return true
	}

	// Read first 512 bytes to detect binary content
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	buf := make([]byte, 512)
	n, err := f.Read(buf)
	if err != nil {
		return false
	}

	// Check for null bytes (common in binary files)
	for i := 0; i < n; i++ {
		if buf[i] == 0 {
			return true
		}
	}

	return false
}
