// Package protocol defines the newline-delimited JSON (NDJSON) messages
// exchanged between the SleepyCleaner app and the sleepycore helper.
//
// Every message is a single line of JSON. The app writes Command values to
// the helper's stdin, and the helper writes Event values to its stdout.
// Diagnostics never go to stdout: the helper logs them to stderr.
package protocol

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Version is the protocol version. Both sides check it and refuse to talk
// when the versions differ, so a stale helper can never feed a new app.
const Version = 1

// Commands accepted by the helper.
const (
	CmdScan   = "scan"
	CmdCancel = "cancel"
)

// Events emitted by the helper.
const (
	EvStarted  = "started"
	EvProgress = "progress"
	EvItem     = "item"
	EvDone     = "done"
	EvError    = "error"
)

// Risk is how safe it is to delete a finding.
type Risk string

const (
	// RiskSafe marks regenerable data: caches, logs, build artifacts.
	RiskSafe Risk = "safe"
	// RiskReview marks things that can be deleted at a cost: re-download,
	// re-configuration, or data the user may still want.
	RiskReview Risk = "review"
	// RiskDangerous marks personal data. The app never suggests deleting it.
	RiskDangerous Risk = "dangerous"
)

// Group is the sidebar section a finding belongs to.
type Group string

const (
	GroupCaches     Group = "caches"
	GroupDeveloper  Group = "developer"
	GroupLogs       Group = "logs"
	GroupBrowsers   Group = "browsers"
	GroupTrash      Group = "trash"
	GroupLargeFiles Group = "largeFiles"
)

// Command is a message from the app to the helper.
type Command struct {
	Version     int          `json:"v"`
	Cmd         string       `json:"cmd"`
	ScanID      string       `json:"scanID,omitempty"`
	RunningApps []RunningApp `json:"runningApps,omitempty"`
}

// RunningApp tells the helper which apps are running right now, so caches of
// a running app can be flagged as "review" instead of "safe".
type RunningApp struct {
	BundleID string `json:"bundleID"`
}

// Event is a message from the helper to the app. Exactly one payload field is
// set, matching Ev.
type Event struct {
	Version  int        `json:"v"`
	Ev       string     `json:"ev"`
	ScanID   string     `json:"scanID,omitempty"`
	Item     *Item      `json:"item,omitempty"`
	Progress *Progress  `json:"progress,omitempty"`
	Summary  *Summary   `json:"summary,omitempty"`
	Error    *ErrorInfo `json:"error,omitempty"`
}

// Item is one finding: a cache folder, a group of build artifacts, a large file.
type Item struct {
	// ID is unique within a scan. The app uses it as the list identity.
	ID string `json:"id"`
	// RuleID selects the localized title and explanation of the finding.
	RuleID string `json:"ruleID"`
	Group  Group  `json:"group"`
	// Name is the display name: an app name, a folder name, or a file name.
	Name string `json:"name"`
	// Path is the location to reveal in Finder.
	Path string `json:"path"`
	// Bytes is the space on disk, counted by allocated blocks.
	Bytes int64 `json:"bytes"`
	// Files is how many files and folders the finding contains.
	Files int64 `json:"files"`
	Risk  Risk  `json:"risk"`
	// Note is an optional localization code that refines the risk,
	// for example "app_running".
	Note string `json:"note,omitempty"`
	// BundleID is set when the finding belongs to an app, so the app can
	// resolve its localized name and icon.
	BundleID string `json:"bundleID,omitempty"`
	// ModifiedUnix is the newest modification time inside the finding,
	// in Unix seconds. Zero when unknown.
	ModifiedUnix int64 `json:"modifiedUnix,omitempty"`
}

// Progress is a throttled snapshot of an ongoing scan.
type Progress struct {
	Files        int64  `json:"files"`
	Items        int    `json:"items"`
	BytesSafe    int64  `json:"bytesSafe"`
	BytesReview  int64  `json:"bytesReview"`
	BytesDanger  int64  `json:"bytesDangerous"`
	CurrentPath  string `json:"currentPath,omitempty"`
	CurrentLabel string `json:"currentLabel,omitempty"`
}

// Summary closes a scan, whether it finished or was cancelled.
type Summary struct {
	DurationMS     int64 `json:"durationMs"`
	FilesScanned   int64 `json:"filesScanned"`
	ItemsFound     int   `json:"itemsFound"`
	BytesSafe      int64 `json:"bytesSafe"`
	BytesReview    int64 `json:"bytesReview"`
	BytesDangerous int64 `json:"bytesDangerous"`
	Cancelled      bool  `json:"cancelled"`
	// Inaccessible lists protected locations the helper was not allowed to
	// read. The list is capped; InaccessibleCount holds the full number.
	Inaccessible      []Inaccessible `json:"inaccessible,omitempty"`
	InaccessibleCount int            `json:"inaccessibleCount,omitempty"`
	// LargeFilesOmitted is how many large files did not fit into the report
	// because only the biggest ones are shown.
	LargeFilesOmitted int `json:"largeFilesOmitted,omitempty"`
}

// Inaccessible describes a location the helper could not read.
type Inaccessible struct {
	RuleID string `json:"ruleID"`
	Path   string `json:"path"`
}

// ErrorInfo describes a fatal helper error.
type ErrorInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Validate checks that a command is well-formed and speaks our version.
func (c Command) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("protocol: unsupported version %d (want %d)", c.Version, Version)
	}
	switch c.Cmd {
	case CmdScan, CmdCancel:
	default:
		return fmt.Errorf("protocol: unknown command %q", c.Cmd)
	}
	if c.ScanID == "" {
		return errors.New("protocol: command without scanID")
	}
	return nil
}

// WriteMessage writes one compact JSON line to w.
func WriteMessage(w io.Writer, message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("protocol: marshal: %w", err)
	}
	data = append(data, '\n')
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("protocol: write: %w", err)
	}
	return nil
}

// maxCommandBytes caps one command line. Real commands are a few kilobytes;
// the cap only protects the helper from a runaway writer.
const maxCommandBytes = 1 << 20

// CommandReader reads Commands from a stream of NDJSON lines.
type CommandReader struct {
	scanner *bufio.Scanner
}

// NewCommandReader returns a reader that consumes commands from r.
func NewCommandReader(r io.Reader) *CommandReader {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxCommandBytes)
	return &CommandReader{scanner: scanner}
}

// Next returns the next valid command. Blank lines are skipped. At the end of
// the stream it returns io.EOF.
func (r *CommandReader) Next() (Command, error) {
	for r.scanner.Scan() {
		line := r.scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var command Command
		if err := json.Unmarshal(line, &command); err != nil {
			return Command{}, fmt.Errorf("protocol: decode command: %w", err)
		}
		if err := command.Validate(); err != nil {
			return Command{}, err
		}
		return command, nil
	}
	if err := r.scanner.Err(); err != nil {
		return Command{}, fmt.Errorf("protocol: read command: %w", err)
	}
	return Command{}, io.EOF
}
