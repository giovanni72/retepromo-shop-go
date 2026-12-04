package errorjournal

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Writer struct {
	mu      sync.RWMutex
	closed  bool
	pending chan []byte
	done    chan struct{}
	dropped atomic.Uint64
}

func (j *Journal) Start() *Writer {
	if !j.Enabled() {
		return nil
	}
	writer := &Writer{pending: make(chan []byte, 256), done: make(chan struct{})}
	go writer.run(j)
	return writer
}

func (w *Writer) Handler() slog.Handler {
	return slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelError, ReplaceAttr: journalAttribute})
}

func (w *Writer) Write(line []byte) (int, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed || len(line) > maxLineBytes {
		w.dropped.Add(1)
		return len(line), nil
	}
	select {
	case w.pending <- bytes.Clone(line):
	default:
		w.dropped.Add(1)
	}
	return len(line), nil
}

func (w *Writer) Close() {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.pending)
	}
	w.mu.Unlock()
	<-w.done
}

func (w *Writer) run(j *Journal) {
	defer close(w.done)
	var rotationDay string
	failed := false
	for line := range w.pending {
		day := time.Now().UTC().Format(dayLayout)
		err := j.append(day, line, day != rotationDay)
		if err != nil {
			if !failed {
				fmt.Fprintln(os.Stderr, "Error journal could not write to private storage")
			}
			failed = true
			continue
		}
		failed, rotationDay = false, day
	}
	if dropped := w.dropped.Load(); dropped > 0 {
		fmt.Fprintf(os.Stderr, "Error journal skipped %d records because of size or queue limits\n", dropped)
	}
}

func (j *Journal) append(day string, line []byte, rotate bool) error {
	root, err := j.openRoot(true)
	if err != nil {
		return err
	}
	defer root.Close()
	file, _, err := openFile(root, day, os.O_APPEND|os.O_CREATE|os.O_WRONLY)
	if err != nil {
		return err
	}
	_, err = file.Write(line)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil || !rotate {
		return closeErr
	}
	days, err := dates(root)
	if err != nil {
		return err
	}
	for len(days) > j.maxFiles {
		last := len(days) - 1
		if days[last] == day && last > 0 {
			last--
		}
		if err := root.Remove(filename(days[last])); err != nil && !os.IsNotExist(err) {
			return err
		}
		days = slices.Delete(days, last, last+1)
	}
	return nil
}

var privateText = regexp.MustCompile(
	`(?i)(?:\b[a-z][a-z0-9+.-]*://[^\s"<>]+|(?:/reset-password/|/register/activation/)[^\s"<>]+|\b(?:sk|rk)_(?:test|live)_[\w-]+|\bwhsec_[\w-]+|\b(?:basic|bearer)\s+[\w./=+-]{8,}|\b(?:password|token|secret|api[_-]?key|authorization|cookie)["']?\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s,;"<>]+)|\b[\w.%+-]+@[\w.-]+\.[a-z]{2,})`,
)

func journalAttribute(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) != 0 {
		return slog.Attr{}
	}
	switch attr.Key {
	case slog.TimeKey:
		if attr.Value.Kind() == slog.KindTime {
			return slog.Time(slog.TimeKey, attr.Value.Time().UTC())
		}
	case slog.LevelKey:
		return slog.String(slog.LevelKey, "ERROR")
	case slog.MessageKey, "method", "path", "location", "type", "request_id", "trace_id", "span_id", "job", "task", "command":
		if attr.Value.Kind() == slog.KindString {
			limit := 512
			if attr.Key == slog.MessageKey {
				limit = 4096
			}
			clean := privateText.ReplaceAllString(attr.Value.String(), "[redacted]")
			if attr.Key == "path" {
				clean, _, _ = strings.Cut(clean, "?")
			}
			if len(clean) > limit {
				clean = strings.ToValidUTF8(clean[:limit], "") + "…"
			}
			return slog.String(attr.Key, clean)
		}
	}
	return slog.Attr{}
}
