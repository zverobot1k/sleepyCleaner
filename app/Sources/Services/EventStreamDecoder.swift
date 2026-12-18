import Foundation

/// Turns a stream of stdout bytes into decoded core events.
///
/// A pipe delivers arbitrary chunks: one line may arrive in pieces, and one
/// chunk may hold several lines. The decoder buffers incomplete lines and
/// returns only complete events. Malformed lines are skipped, so one bad
/// message can never stall or crash the UI. Not thread-safe on its own:
/// callers feed it from a single serial context.
struct EventStreamDecoder {
    private var buffer = Data()
    private let decoder = JSONDecoder()

    /// Adds a chunk of bytes and returns every event completed by it.
    mutating func append(_ chunk: Data) -> [CoreEvent] {
        buffer.append(chunk)
        return drainCompleteLines()
    }

    /// Returns whatever is left after the stream has ended, even without a
    /// trailing newline.
    mutating func finish() -> [CoreEvent] {
        guard !buffer.isEmpty else { return [] }
        let line = buffer
        buffer.removeAll(keepingCapacity: false)
        if let event = decode(line) {
            return [event]
        }
        return []
    }

    private mutating func drainCompleteLines() -> [CoreEvent] {
        var events: [CoreEvent] = []
        while let newline = buffer.firstIndex(of: 0x0A) {
            let line = buffer[buffer.startIndex..<newline]
            buffer.removeSubrange(buffer.startIndex...newline)
            if let event = decode(line) {
                events.append(event)
            }
        }
        return events
    }

    private func decode(_ line: Data) -> CoreEvent? {
        let trimmed = line.drop { $0 == 0x20 || $0 == 0x09 || $0 == 0x0D }
        guard !trimmed.isEmpty else { return nil }
        return try? decoder.decode(CoreEvent.self, from: Data(trimmed))
    }
}
