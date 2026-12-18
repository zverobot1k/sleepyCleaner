import Foundation

/// Lifecycle of a scan session.
enum ScanPhase: Equatable, Sendable {
    case idle
    case scanning
    case results
    /// The scan could not run. The associated value is a localization code.
    case failed(code: String)
}

/// Pure state machine that turns core events into what the UI shows.
/// It has no dependencies, so every transition is covered by unit tests.
struct ScanState: Equatable, Sendable {
    private(set) var phase: ScanPhase = .idle
    private(set) var items: [ScanItem] = []
    private(set) var progress: ScanProgress = .zero
    private(set) var summary: ScanSummary?

    /// Applies one event. Events that do not match the current phase are ignored.
    mutating func apply(_ event: CoreEvent) {
        guard event.v == CoreEvent.protocolVersion else {
            phase = .failed(code: "protocol_version")
            return
        }

        switch event.ev {
        case CoreEvent.startedEventName:
            guard phase == .idle || phase.isFailed else { return }
            phase = .scanning

        case CoreEvent.itemEventName:
            guard phase == .scanning, let item = event.item else { return }
            items.append(item)

        case CoreEvent.progressEventName:
            guard phase == .scanning, let progress = event.progress else { return }
            self.progress = progress

        case CoreEvent.doneEventName:
            guard phase == .scanning, let summary = event.summary else { return }
            self.summary = summary
            phase = .results

        case CoreEvent.errorEventName:
            let code = event.error?.code ?? "unknown"
            phase = .failed(code: code)

        default:
            break
        }
    }

    /// Applies a whole batch of events in arrival order.
    mutating func apply(_ events: [CoreEvent]) {
        for event in events {
            apply(event)
        }
    }
}

extension ScanPhase {
    var isFailed: Bool {
        if case .failed = self { return true }
        return false
    }

    var isScanning: Bool { self == .scanning }
    var isIdle: Bool { self == .idle }
    var showsResults: Bool { self == .results }
}
