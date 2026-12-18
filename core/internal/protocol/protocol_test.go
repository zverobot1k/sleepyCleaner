package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestWriteMessageProducesSingleLine(t *testing.T) {
	var buf bytes.Buffer
	event := Event{
		Version: Version,
		Ev:      EvItem,
		ScanID:  "scan-1",
		Item: &Item{
			ID:     "app-caches:com.example.App",
			RuleID: "app-caches",
			Group:  GroupCaches,
			Name:   "com.example.App",
			Path:   "/Users/test/Library/Caches/com.example.App",
			Bytes:  4096,
			Files:  3,
			Risk:   RiskSafe,
		},
	}

	if err := WriteMessage(&buf, event); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}

	out := buf.String()
	if strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
		t.Fatalf("want exactly one trailing newline, got %q", out)
	}

	var decoded Event
	if err := json.Unmarshal([]byte(strings.TrimSuffix(out, "\n")), &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Item == nil || decoded.Item.ID != event.Item.ID || decoded.Item.Risk != RiskSafe {
		t.Fatalf("unexpected decoded event: %+v", decoded)
	}
}

func TestWriteMessageOmitsEmptyOptionalFields(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteMessage(&buf, Event{Version: Version, Ev: EvDone, Summary: &Summary{ItemsFound: 2}}); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}
	if strings.Contains(buf.String(), `"item"`) || strings.Contains(buf.String(), `"error"`) {
		t.Fatalf("optional fields must be omitted, got %s", buf.String())
	}
}

func TestCommandReaderReadsCommandsAndSkipsBlankLines(t *testing.T) {
	input := strings.Join([]string{
		`{"v":1,"cmd":"scan","scanID":"s1","runningApps":[{"bundleID":"com.example.App"}]}`,
		"",
		`{"v":1,"cmd":"cancel","scanID":"s1"}`,
	}, "\n") + "\n"

	reader := NewCommandReader(strings.NewReader(input))

	first, err := reader.Next()
	if err != nil {
		t.Fatalf("first command: %v", err)
	}
	if first.Cmd != CmdScan || first.ScanID != "s1" || len(first.RunningApps) != 1 {
		t.Fatalf("unexpected first command: %+v", first)
	}

	second, err := reader.Next()
	if err != nil {
		t.Fatalf("second command: %v", err)
	}
	if second.Cmd != CmdCancel {
		t.Fatalf("unexpected second command: %+v", second)
	}

	if _, err := reader.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("want io.EOF at end of stream, got %v", err)
	}
}

func TestCommandReaderRejectsBadInput(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "invalid json", input: "{not json}\n"},
		{name: "wrong version", input: `{"v":2,"cmd":"scan","scanID":"s1"}`},
		{name: "unknown command", input: `{"v":1,"cmd":"delete","scanID":"s1"}`},
		{name: "missing scan id", input: `{"v":1,"cmd":"scan"}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader := NewCommandReader(strings.NewReader(test.input + "\n"))
			if _, err := reader.Next(); err == nil {
				t.Fatal("want an error, got nil")
			}
		})
	}
}
