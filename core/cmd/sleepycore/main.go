// Command sleepycore is the Go helper that scans the disk on behalf of the
// SleepyCleaner app. It speaks newline-delimited JSON over stdin/stdout; see
// internal/protocol for the message format. Diagnostics go to stderr only.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
)

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "sleepycore:", err)
		os.Exit(1)
	}
}

// run processes commands until the app closes our stdin or sends cancel for
// the active scan. One helper process serves one scan session.
func run(in io.Reader, out io.Writer) error {
	commands := protocol.NewCommandReader(in)
	for {
		command, err := commands.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}

		switch command.Cmd {
		case protocol.CmdScan:
			if err := handleScan(out, command); err != nil {
				return err
			}
		case protocol.CmdCancel:
			// The skeleton scan finishes immediately, so there is nothing to
			// cancel yet. The real scanner is wired in by the next change.
		}
	}
}

// handleScan runs a single scan and streams events to out.
func handleScan(out io.Writer, command protocol.Command) error {
	started := time.Now()
	if err := protocol.WriteMessage(out, protocol.Event{
		Version: protocol.Version,
		Ev:      protocol.EvStarted,
		ScanID:  command.ScanID,
	}); err != nil {
		return err
	}

	return protocol.WriteMessage(out, protocol.Event{
		Version: protocol.Version,
		Ev:      protocol.EvDone,
		ScanID:  command.ScanID,
		Summary: &protocol.Summary{
			DurationMS: time.Since(started).Milliseconds(),
		},
	})
}
