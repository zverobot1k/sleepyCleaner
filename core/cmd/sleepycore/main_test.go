package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
)

func decodeEvents(t *testing.T, output string) []protocol.Event {
	t.Helper()

	var events []protocol.Event
	for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		var event protocol.Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("decode event %q: %v", line, err)
		}
		events = append(events, event)
	}
	return events
}

func TestRunAnswersScanWithStartedAndDone(t *testing.T) {
	input := `{"v":1,"cmd":"scan","scanID":"scan-42"}` + "\n"
	var out bytes.Buffer

	if err := run(strings.NewReader(input), &out); err != nil {
		t.Fatalf("run: %v", err)
	}

	events := decodeEvents(t, out.String())
	if len(events) != 2 {
		t.Fatalf("want 2 events, got %d: %s", len(events), out.String())
	}
	if events[0].Ev != protocol.EvStarted || events[0].ScanID != "scan-42" {
		t.Errorf("unexpected first event: %+v", events[0])
	}
	if events[1].Ev != protocol.EvDone || events[1].Summary == nil || events[1].ScanID != "scan-42" {
		t.Errorf("unexpected last event: %+v", events[1])
	}
}

func TestRunReturnsErrorOnMalformedCommand(t *testing.T) {
	if err := run(strings.NewReader("not json\n"), &bytes.Buffer{}); err == nil {
		t.Fatal("want an error, got nil")
	}
}
