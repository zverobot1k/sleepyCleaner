// Command sleepycore is the Go helper that scans the disk on behalf of the
// SleepyCleaner app. It speaks newline-delimited JSON over stdin/stdout; see
// internal/protocol for the message format. Diagnostics go to stderr only.
//
// The helper is a short-lived read-only process: the app starts it for one
// scan and closes its stdin when the scan is done, at which point the helper
// exits and its Go runtime leaves memory.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"golang.org/x/sys/unix"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
	"github.com/zverobot1k/sleepyCleaner/core/internal/scanner"
)

func main() {
	// Low priority: a background scan must never make the Mac feel slow.
	_ = unix.Setpriority(unix.PRIO_PROCESS, 0, 10)
	// Hard memory ceiling: findings are streamed, so a runaway allocation is
	// a bug and must not compete with the user's apps for memory.
	debug.SetMemoryLimit(128 << 20)
	debug.SetGCPercent(50)

	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "sleepycore:", err)
		os.Exit(1)
	}
}

// readResult is one command or a read error from the app.
type readResult struct {
	command protocol.Command
	err     error
}

// readCommands feeds commands from in to results until EOF or an error.
func readCommands(in io.Reader, results chan<- readResult) {
	defer close(results)
	reader := protocol.NewCommandReader(in)
	for {
		command, err := reader.Next()
		results <- readResult{command: command, err: err}
		if err != nil {
			return
		}
	}
}

// run processes commands until the app closes our stdin (after the scan is
// done, or because it quit) or sends a scan/error we cannot recover from. One
// helper process serves one scan session, but cancel must be handled while a
// scan is running, so commands are read concurrently with the scan.
func run(in io.Reader, out io.Writer) error {
	results := make(chan readResult)
	go readCommands(in, results)

	var (
		cancel   context.CancelFunc
		finished chan error
		scanID   string
	)

	// stopScan cancels the active scan and waits for its goroutine to
	// return, so nothing writes to out after run returns.
	stopScan := func() error {
		if cancel == nil {
			return nil
		}
		cancel()
		err := <-finished
		cancel = nil
		finished = nil
		return err
	}

	for {
		select {
		case result, ok := <-results:
			if !ok || errors.Is(result.err, io.EOF) {
				// stdin closed: the app is done with this helper. Stop any
				// running scan and exit cleanly.
				return stopScan()
			}
			if result.err != nil {
				if err := stopScan(); err != nil {
					return err
				}
				return result.err
			}

			switch result.command.Cmd {
			case protocol.CmdScan:
				if err := stopScan(); err != nil {
					return err
				}
				ctx, cancelFunc := context.WithCancel(context.Background())
				done := make(chan error, 1)
				cancel = cancelFunc
				finished = done
				scanID = result.command.ScanID
				command := result.command
				go func() {
					done <- handleScan(ctx, out, command)
				}()
			case protocol.CmdCancel:
				// A cancel stops the scan it names and nothing else.
				if cancel != nil && result.command.ScanID == scanID {
					cancel()
				}
			}
		case err := <-finished:
			// The scan ended on its own. Wait for the next command; if the
			// scan failed, report it and exit.
			cancel = nil
			finished = nil
			if err != nil {
				return err
			}
		}
	}
}

// handleScan runs one scan and streams events to out. The scanner serializes
// writes, so out needs no extra locking here.
func handleScan(ctx context.Context, out io.Writer, command protocol.Command) error {
	runningApps := make([]string, 0, len(command.RunningApps))
	for _, app := range command.RunningApps {
		runningApps = append(runningApps, app.BundleID)
	}

	_, err := scanner.Run(ctx, scanner.Config{
		ScanID:      command.ScanID,
		RunningApps: runningApps,
	}, func(event protocol.Event) error {
		return protocol.WriteMessage(out, event)
	})
	if err == nil {
		return nil
	}

	// Best effort: tell the app why the helper is about to exit. If out is
	// already broken this fails too and the app sees the missing process.
	_ = protocol.WriteMessage(out, protocol.Event{
		Version: protocol.Version,
		Ev:      protocol.EvError,
		ScanID:  command.ScanID,
		Error:   &protocol.ErrorInfo{Code: "scan_failed", Message: err.Error()},
	})
	return err
}
