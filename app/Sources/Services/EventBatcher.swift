import Foundation

/// Groups high-frequency core events so SwiftUI redraws at most about twenty
/// times per second during a scan. Boundary events (`started`, `done`,
/// `error`) flush immediately so phase changes never wait for the timer.
struct EventBatcher {
    /// Minimum delay between two regular flushes.
    static let interval: TimeInterval = 0.05

    private var lastFlush: TimeInterval = 0
    private var pending: [CoreEvent] = []

    /// Adds an event. Returns the events that should be applied right now;
    /// the rest wait for the next call or for `flush(at:)`.
    mutating func add(_ event: CoreEvent, now: TimeInterval) -> [CoreEvent] {
        pending.append(event)
        guard Self.flushesImmediately(event) || now - lastFlush >= Self.interval else {
            return []
        }
        return flush(at: now)
    }

    /// Returns everything that is still waiting and restarts the interval.
    mutating func flush(at now: TimeInterval) -> [CoreEvent] {
        guard !pending.isEmpty else { return [] }
        lastFlush = now
        let batch = pending
        pending.removeAll(keepingCapacity: true)
        return batch
    }

    private static func flushesImmediately(_ event: CoreEvent) -> Bool {
        switch event.ev {
        case CoreEvent.startedEventName, CoreEvent.doneEventName, CoreEvent.errorEventName:
            return true
        default:
            return false
        }
    }
}
