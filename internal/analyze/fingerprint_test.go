package analyze

import (
	"testing"
	"time"

	"logs-watcher/internal/ingest"
)

func TestFingerprintEventsStable(t *testing.T) {
	events := []ingest.Event{
		{Timestamp: time.Now(), Message: "[2026-02-05 08:22:29] production.ERROR: failed id=123 user=456"},
		{Timestamp: time.Now(), Message: "[2026-02-05 08:22:30] production.ERROR: failed id=999 user=888"},
	}
	fp1 := FingerprintEvents(events, 60)
	fp2 := FingerprintEvents(events, 60)
	if fp1 == "" || fp2 == "" || fp1 != fp2 {
		t.Fatalf("expected stable fingerprint, got %q and %q", fp1, fp2)
	}
}
