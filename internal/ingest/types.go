package ingest

import "time"

type Event struct {
	Timestamp time.Time
	Level     string
	Service   string
	Message   string
	Tags      map[string]string
	Raw       string
	Source    string
}

// Source defines a log ingestion source.
type Source interface {
	Fetch(window time.Duration, maxEvents int) ([]Event, error)
	Name() string
}
