package local

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"logs-watcher/internal/config"
	"logs-watcher/internal/ingest"
	"logs-watcher/internal/state"
)

type Source struct {
	Cfg      config.LocalConfig
	Store    *state.Store
	Location *time.Location
}

func (s Source) Name() string { return "local" }

func (s Source) Fetch(window time.Duration, maxEvents int) ([]ingest.Event, error) {
	if len(s.Cfg.Paths) == 0 {
		return nil, errors.New("no local paths configured")
	}
	if maxEvents <= 0 {
		maxEvents = 10000
	}
	cutoff := time.Now().Add(-window)
	var events []ingest.Event
	for _, pattern := range s.Cfg.Paths {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		for _, path := range matches {
			fi, err := os.Stat(path)
			if err != nil {
				continue
			}
			if fi.ModTime().Before(cutoff) {
				continue
			}
			offsetKey := fmt.Sprintf("local:%s", path)
			var offset int64
			if s.Store != nil {
				if v, ok := s.Store.Get(offsetKey); ok {
					offset = v
				}
			}
			if offset > fi.Size() {
				offset = 0
			}
			fileEvents, newOffset, err := readFile(path, s.Cfg.MaxBytes, offset, maxEvents-len(events), s.Cfg.TimestampFormats, s.Location, cutoff)
			if err != nil {
				continue
			}
			events = append(events, fileEvents...)
			if s.Store != nil {
				s.Store.Set(offsetKey, newOffset)
				_ = s.Store.Save()
			}
			if len(events) >= maxEvents {
				return events, nil
			}
		}
	}
	return events, nil
}

func readFile(path string, maxBytes int64, startOffset int64, maxEvents int, tsFormats []string, loc *time.Location, cutoff time.Time) ([]ingest.Event, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, startOffset, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, startOffset, err
	}
	if maxBytes > 0 && fi.Size() > maxBytes {
		_, err = f.Seek(-maxBytes, 0o2)
		if err != nil {
			_, _ = f.Seek(0, 0)
		}
		startOffset = 0
	} else if startOffset > 0 {
		_, err = f.Seek(startOffset, 0)
		if err != nil {
			_, _ = f.Seek(0, 0)
			startOffset = 0
		}
	}

	scanner := bufio.NewScanner(f)
	var events []ingest.Event
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		ts := fi.ModTime()
		if parsed, ok := parseTimestamp(line, tsFormats, loc); ok {
			ts = parsed
		}
		if !cutoff.IsZero() && ts.Before(cutoff) {
			continue
		}
		events = append(events, ingest.Event{
			Timestamp: ts,
			Message:   line,
			Raw:       line,
			Source:    path,
		})
		if maxEvents > 0 && len(events) >= maxEvents {
			break
		}
	}
	newOffset, _ := f.Seek(0, 1)
	return events, newOffset, scanner.Err()
}

func parseTimestamp(line string, layouts []string, loc *time.Location) (time.Time, bool) {
	if len(layouts) == 0 {
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.UTC
	}
	tokens := strings.Fields(line)
	if len(tokens) == 0 {
		return time.Time{}, false
	}
	maxTokens := len(tokens)
	if maxTokens > 4 {
		maxTokens = 4
	}
	for _, layout := range layouts {
		for i := 1; i <= maxTokens; i++ {
			cand := strings.Join(tokens[:i], " ")
			if ts, err := time.ParseInLocation(layout, cand, loc); err == nil {
				return ts, true
			}
		}
	}
	return time.Time{}, false
}
