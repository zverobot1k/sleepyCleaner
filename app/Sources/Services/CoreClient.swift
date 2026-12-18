import Foundation
import os

/// Reads NDJSON events from the helper's stdout and hands them to the caller
/// in arrival order.
///
/// `FileHandle` delivers readability callbacks one at a time on a private
/// queue, so the decoder and the handler below are never touched concurrently;
/// that is what makes `@unchecked Sendable` safe here.
final class EventReader: @unchecked Sendable {
    private let handle: FileHandle
    private let onEvents: @Sendable ([CoreEvent]) -> Void
    private let onFinish: @Sendable () -> Void
    private var decoder = EventStreamDecoder()

    init(
        handle: FileHandle,
        onEvents: @escaping @Sendable ([CoreEvent]) -> Void,
        onFinish: @escaping @Sendable () -> Void
    ) {
        self.handle = handle
        self.onEvents = onEvents
        self.onFinish = onFinish
    }

    /// Starts listening for output. Call once, right after the process launches.
    func start() {
        handle.readabilityHandler = { [self] handle in
            let chunk = handle.availableData
            if chunk.isEmpty {
                handle.readabilityHandler = nil
                let tail = decoder.finish()
                if !tail.isEmpty {
                    onEvents(tail)
                }
                onFinish()
            } else {
                let events = decoder.append(chunk)
                if !events.isEmpty {
                    onEvents(events)
                }
            }
        }
    }

    /// Stops listening. Safe to call at any time.
    func stop() {
        handle.readabilityHandler = nil
    }
}

/// Owns one sleepycore helper process: spawns it, writes commands to its stdin
/// and publishes decoded events. The helper lives only for the duration of a
/// scan; `closeInput()` lets it exit on its own.
@MainActor
final class CoreClient {
    /// Events decoded from the helper's stdout, in arrival order. Finishes
    /// when the helper closes its output or the client is terminated.
    let events: AsyncStream<CoreEvent>

    private nonisolated static let logger = Logger(subsystem: "com.sleepycleaner.app", category: "core")

    private let process = Process()
    private let inputPipe = Pipe()
    private let outputPipe = Pipe()
    private let errorPipe = Pipe()
    private let continuation: AsyncStream<CoreEvent>.Continuation
    private var reader: EventReader?
    private var didLaunch = false

    init(helperURL: URL) {
        (events, continuation) = AsyncStream<CoreEvent>.makeStream()
        process.executableURL = helperURL
        process.standardInput = inputPipe
        process.standardOutput = outputPipe
        process.standardError = errorPipe
    }

    /// Launches the helper and asks it to start scanning.
    func start(scanID: String, runningBundleIDs: [String]) throws {
        let reader = EventReader(
            handle: outputPipe.fileHandleForReading,
            onEvents: { [continuation] events in
                for event in events {
                    continuation.yield(event)
                }
            },
            onFinish: { [continuation] in
                continuation.finish()
            }
        )
        self.reader = reader

        try process.run()
        didLaunch = true
        reader.start()
        forwardStandardError()
        try send(.scan(scanID: scanID, runningBundleIDs: runningBundleIDs))
    }

    /// Asks the helper to stop the current scan. It answers with a cancelled summary.
    func cancel(scanID: String) {
        try? send(.cancel(scanID: scanID))
    }

    /// Closes the helper's stdin: after the current scan it sees EOF and exits.
    func closeInput() {
        try? inputPipe.fileHandleForWriting.close()
    }

    /// Stops the helper immediately. Used when a scan session is abandoned.
    func terminate() {
        reader?.stop()
        reader = nil
        closeInput()
        if didLaunch && process.isRunning {
            process.terminate()
        }
        continuation.finish()
    }

    private func send(_ command: CoreCommand) throws {
        var data = try JSONEncoder().encode(command)
        data.append(0x0A)
        try inputPipe.fileHandleForWriting.write(contentsOf: data)
    }

    /// Helper diagnostics go to stderr; mirror them into the system log.
    private func forwardStandardError() {
        errorPipe.fileHandleForReading.readabilityHandler = { handle in
            let chunk = handle.availableData
            if chunk.isEmpty {
                handle.readabilityHandler = nil
                return
            }
            if let text = String(data: chunk, encoding: .utf8) {
                Self.logger.debug("sleepycore: \(text, privacy: .public)")
            }
        }
    }
}
