package errorjournal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"golang.org/x/sys/unix"
)

const (
	dayLayout    = "2006-01-02"
	windowSize   = 256 << 10
	maxLineBytes = 32 << 10
	pageSize     = 100
)

var (
	ErrInvalid = errors.New("invalid error journal filter")
	ErrBusy    = errors.New("error journal readers busy")
)

type Journal struct {
	path     string
	public   string
	media    string
	maxFiles int
	readers  chan struct{}
}

type Entry struct {
	Time    time.Time `json:"time"`
	Message string    `json:"msg"`
	Details string    `json:"details"`
}

type Page struct {
	Dates   []string `json:"dates"`
	Date    string   `json:"date"`
	Entries []Entry  `json:"entries"`
	Before  *int64   `json:"before"`
	Skipped bool     `json:"skipped"`
}

func New(env *config.Env) *Journal {
	if !env.Bool("ERROR_JOURNAL_ENABLED", true) {
		return &Journal{}
	}
	project := config.Root()
	media := absolute(project, env.String("CATALOG_MEDIA_ROOT", "storage/app/private/catalog-media"))
	path := absolute(project, env.String("ERROR_JOURNAL_ROOT", filepath.Join(filepath.Dir(media), "error-journal")))
	return &Journal{
		path: path, public: filepath.Join(project, "public"), media: media,
		maxFiles: max(2, min(365, env.Int("ERROR_JOURNAL_MAX_FILES", 30))), readers: make(chan struct{}, 2),
	}
}

func (j *Journal) Enabled() bool { return j.path != "" }

func (j *Journal) Read(ctx context.Context, day string, before *int64) (Page, error) {
	page := Page{Dates: []string{}, Entries: []Entry{}}
	if day != "" && !validDay(day) || before != nil && (*before <= 0 || day == "") {
		return page, ErrInvalid
	}
	select {
	case j.readers <- struct{}{}:
		defer func() { <-j.readers }()
	case <-ctx.Done():
		return page, ctx.Err()
	default:
		return page, ErrBusy
	}
	root, err := j.openRoot(false)
	if errors.Is(err, fs.ErrNotExist) && day == "" {
		return page, nil
	}
	if err != nil {
		return page, err
	}
	defer root.Close()

	page.Dates, err = dates(root)
	if err != nil || len(page.Dates) == 0 && day == "" {
		return page, err
	}
	if day == "" {
		day = page.Dates[0]
	}
	page.Date = day
	if !slices.Contains(page.Dates, day) {
		return page, fs.ErrNotExist
	}

	file, size, err := openFile(root, day, os.O_RDONLY)
	if err != nil {
		return page, err
	}
	defer file.Close()
	end := size
	if before != nil {
		end = *before
	}
	if end > size {
		return page, ErrInvalid
	}
	start := max(0, end-windowSize)
	window, err := io.ReadAll(io.NewSectionReader(file, start, end-start))
	if err != nil {
		return page, err
	}
	readEntries(&page, window, start)
	return page, nil
}

func readEntries(page *Page, window []byte, start int64) {
	first := 0
	if start > 0 {
		first = bytes.IndexByte(window, '\n') + 1
		if first == 0 {
			page.Before, page.Skipped = &start, true
			return
		}
	}
	last := bytes.LastIndexByte(window, '\n') + 1
	if last > first {
		offset := last
		for offset > first && len(page.Entries) < pageSize {
			previous := bytes.LastIndexByte(window[first:offset-1], '\n') + first + 1
			if entry, ok := parseEntry(window[previous:offset]); ok {
				page.Entries = append(page.Entries, entry)
			} else {
				page.Skipped = true
			}
			offset = previous
		}
		if position := start + int64(offset); position > 0 {
			page.Before = &position
		}
		return
	}
	if start > 0 {
		page.Before, page.Skipped = &start, true
	}
}

func parseEntry(line []byte) (Entry, bool) {
	var record struct {
		Entry
		Level string `json:"level"`
	}
	if len(line) > maxLineBytes || json.Unmarshal(line, &record) != nil ||
		record.Level != "ERROR" || record.Time.IsZero() || record.Message == "" {
		return Entry{}, false
	}
	var details bytes.Buffer
	if err := json.Indent(&details, bytes.TrimSpace(line), "", "  "); err != nil {
		return Entry{}, false
	}
	record.Details = details.String()
	return record.Entry, true
}

func (j *Journal) openRoot(create bool) (*os.Root, error) {
	if within(j.path, j.public) || within(j.path, j.media) {
		return nil, errors.New("error journal requires a separate private directory")
	}
	if create {
		if err := os.MkdirAll(j.path, 0o700); err != nil {
			return nil, err
		}
	}
	info, err := os.Lstat(j.path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("error journal requires a private directory")
	}
	resolved, err := filepath.EvalSymlinks(j.path)
	if err != nil {
		return nil, err
	}
	for _, directory := range []string{j.public, j.media} {
		if protected, err := filepath.EvalSymlinks(directory); err == nil && within(resolved, protected) {
			return nil, errors.New("error journal requires a separate private directory")
		}
	}
	return os.OpenRoot(j.path)
}

func openFile(root *os.Root, day string, flags int) (*os.File, int64, error) {
	file, err := root.OpenFile(filename(day), flags|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		file.Close()
		return nil, 0, errors.New("error journal requires a private regular file")
	}
	return file, info.Size(), nil
}

func dates(root *os.Root) ([]string, error) {
	directory, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	entries, err := directory.ReadDir(1025)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) > 1024 {
		return nil, errors.New("too many files in the error journal directory")
	}
	days := []string{}
	for _, entry := range entries {
		day, ok := strings.CutPrefix(entry.Name(), "errors.")
		if !ok {
			continue
		}
		day, ok = strings.CutSuffix(day, ".jsonl")
		if ok && validDay(day) && entry.Type().IsRegular() {
			days = append(days, day)
		}
	}
	slices.SortFunc(days, func(a, b string) int { return strings.Compare(b, a) })
	return days, nil
}

func filename(day string) string { return "errors." + day + ".jsonl" }

func validDay(day string) bool {
	parsed, err := time.Parse(dayLayout, day)
	return err == nil && parsed.Format(dayLayout) == day
}

func absolute(root, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(root, path)
}

func within(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
