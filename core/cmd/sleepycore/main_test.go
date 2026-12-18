package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
)

// newTestHome creates a small fake home directory and points HOME at it, so
// scans started by run() never touch the real user's files.
func newTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	mustWriteFile(t, filepath.Join(home, "Library", "Caches", "com.example.App", "cache.bin"), 8_192)
	mustWriteFile(t, filepath.Join(home, "Library", "Caches", "com.running.App", "cache.bin"), 4_096)
	t.Setenv("HOME", home)
	return home
}

func mustWriteFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), size), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func allocated(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("unexpected stat type for %s", path)
	}
	return stat.Blocks * 512
}

// driveHelper runs the helper with pipe stdin/stdout, like the app does:
// interact sends commands and reads events while the helper is alive; after
// it returns stdin is closed (the app does this after done) and the helper is
// awaited.
func driveHelper(t *testing.T, interact func(send func(string), next func() (protocol.Event, bool))) error {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	runDone := make(chan error, 1)
	go func() {
		err := run(inR, outW)
		_ = outW.Close()
		runDone <- err
	}()

	lines := make(chan string)
	go func() {
		defer close(lines)
		reader := bufio.NewScanner(outR)
		reader.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for reader.Scan() {
			lines <- reader.Text()
		}
		if err := reader.Err(); err != nil {
			t.Errorf("read helper output: %v", err)
		}
	}()

	next := func() (protocol.Event, bool) {
		line, ok := <-lines
		if !ok {
			return protocol.Event{}, false
		}
		var event protocol.Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Errorf("helper wrote invalid JSON %q: %v", line, err)
			return protocol.Event{}, false
		}
		return event, true
	}
	send := func(line string) {
		if _, err := io.WriteString(inW, line+"\n"); err != nil {
			t.Errorf("write command: %v", err)
		}
	}

	interact(send, next)
	_ = inW.Close()
	// Drain output until the helper exits, so the reader goroutine finishes.
	for range lines {
	}
	return <-runDone
}

func readUntilDone(t *testing.T, next func() (protocol.Event, bool)) []protocol.Event {
	t.Helper()
	var events []protocol.Event
	for {
		event, ok := next()
		if !ok {
			t.Fatal("helper closed its output before done")
		}
		events = append(events, event)
		if event.Ev == protocol.EvDone {
			return events
		}
	}
}

func TestRunAnswersScanWithStartedItemsAndDone(t *testing.T) {
	home := newTestHome(t)
	exampleBytes := allocated(t, filepath.Join(home, "Library", "Caches", "com.example.App", "cache.bin"))
	runningBytes := allocated(t, filepath.Join(home, "Library", "Caches", "com.running.App", "cache.bin"))

	var events []protocol.Event
	err := driveHelper(t, func(send func(string), next func() (protocol.Event, bool)) {
		send(`{"v":1,"cmd":"scan","scanID":"scan-42","runningApps":[{"bundleID":"com.running.App"}]}`)
		events = readUntilDone(t, next)
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if len(events) < 3 {
		t.Fatalf("want started, items and done, got %d events: %+v", len(events), events)
	}
	for i, event := range events {
		if event.Version != protocol.Version || event.ScanID != "scan-42" {
			t.Errorf("event %d has version %d scanID %q", i, event.Version, event.ScanID)
		}
	}
	if events[0].Ev != protocol.EvStarted {
		t.Errorf("first event = %q, want started", events[0].Ev)
	}
	last := events[len(events)-1]
	if last.Ev != protocol.EvDone || last.Summary == nil {
		t.Fatalf("unexpected last event: %+v", last)
	}
	summary := last.Summary
	if summary.Cancelled || summary.ItemsFound != 2 || summary.BytesSafe != exampleBytes || summary.BytesReview != runningBytes || summary.BytesDangerous != 0 {
		t.Errorf("unexpected summary: %+v (example %d, running %d)", summary, exampleBytes, runningBytes)
	}

	items := make(map[string]protocol.Item)
	for _, event := range events {
		if event.Ev == protocol.EvItem && event.Item != nil {
			items[event.Item.ID] = *event.Item
		}
	}
	if len(items) != 2 {
		t.Fatalf("want 2 items, got %d: %+v", len(items), items)
	}
	if item := items["app-caches:com.example.App"]; item.Risk != protocol.RiskSafe || item.Bytes != exampleBytes {
		t.Errorf("unexpected example cache item: %+v", item)
	}
	if item := items["app-caches:com.running.App"]; item.Risk != protocol.RiskReview || item.Note != "app_running" || item.Bytes != runningBytes {
		t.Errorf("unexpected running app cache item: %+v", item)
	}
}

func TestRunStopsTheScanOnCancelCommand(t *testing.T) {
	home := newTestHome(t)
	for i := 0; i < 60; i++ {
		for j := 0; j < 30; j++ {
			mustWriteFile(t, filepath.Join(home, "Library", "Caches", fmt.Sprintf("com.busy.App%02d", i), fmt.Sprintf("file-%02d.bin", j)), 256)
		}
	}

	var events []protocol.Event
	err := driveHelper(t, func(send func(string), next func() (protocol.Event, bool)) {
		send(`{"v":1,"cmd":"scan","scanID":"scan-running"}`)

		started, ok := next()
		if !ok || started.Ev != protocol.EvStarted {
			t.Fatalf("want started event first, got %+v", started)
		}
		events = append(events, started)

		send(`{"v":1,"cmd":"cancel","scanID":"scan-running"}`)
		events = append(events, readUntilDone(t, next)...)
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	last := events[len(events)-1]
	if last.Ev != protocol.EvDone || last.Summary == nil {
		t.Fatalf("unexpected last event: %+v", last)
	}
	if !last.Summary.Cancelled {
		t.Errorf("Cancelled = false, want true after a cancel command")
	}
	for _, event := range events {
		if event.ScanID != "scan-running" {
			t.Errorf("event %s has scanID %q", event.Ev, event.ScanID)
		}
		if event.Ev == protocol.EvError {
			t.Errorf("unexpected error event: %+v", event.Error)
		}
	}
}

func TestRunReturnsErrorOnMalformedCommand(t *testing.T) {
	newTestHome(t)
	err := driveHelper(t, func(send func(string), next func() (protocol.Event, bool)) {
		send("not json")
		if event, ok := next(); ok {
			t.Errorf("helper produced %+v after a malformed command", event)
		}
	})
	if err == nil {
		t.Fatal("want an error, got nil")
	}
}
