import Foundation
import Observation

/// Bundle identifiers of apps running right now. The core uses the list to
/// mark caches of running apps as "review" instead of "safe".
@MainActor
enum RunningApps {
    static func currentBundleIDs() -> [String] {
        NSWorkspaceBridge.runningBundleIDs()
    }
}

/// Owns the scan session: runs the Go helper, feeds its events into the pure
/// `ScanState` reducer and makes sure the helper stops once the scan is over.
@MainActor
@Observable
final class AppModel {
    private(set) var state = ScanState()

    private var client: CoreClient?
    private var scanTask: Task<Void, Never>?
    private var activeScanID: String?
    private let helperURL: URL

    init(helperURL: URL = AppModel.defaultHelperURL) {
        self.helperURL = helperURL
    }

    /// The helper is embedded into the app bundle at `Contents/Helpers/sleepycore`.
    static var defaultHelperURL: URL {
        Bundle.main.bundleURL.appending(path: "Contents/Helpers/sleepycore")
    }

    /// Starts a new scan, replacing any previous results.
    func startScan() {
        guard !state.phase.isScanning else { return }
        resetSession()
        state = ScanState()

        let scanID = UUID().uuidString
        activeScanID = scanID

        let client = CoreClient(helperURL: helperURL)
        self.client = client

        scanTask = Task { [weak self] in
            guard let self else { return }
            do {
                try client.start(scanID: scanID, runningBundleIDs: RunningApps.currentBundleIDs())
            } catch {
                self.state.apply(.failure(code: "helper_unavailable", message: String(describing: error)))
                self.finishSession(client)
                return
            }
            await self.consume(events: client.events, from: client)
        }
    }

    /// Asks the helper to stop. Partial results arrive as a cancelled summary.
    func cancelScan() {
        guard let activeScanID, let client else { return }
        client.cancel(scanID: activeScanID)
    }

    private func consume(events: AsyncStream<CoreEvent>, from client: CoreClient) async {
        var batcher = EventBatcher()
        for await event in events {
            let now = ProcessInfo.processInfo.systemUptime
            for ready in batcher.add(event, now: now) {
                apply(ready, from: client)
            }
        }
        for ready in batcher.flush(at: ProcessInfo.processInfo.systemUptime) {
            apply(ready, from: client)
        }
        // Only the active session may report an early exit: an abandoned
        // session must not touch the state of the scan that replaced it.
        if self.client === client {
            if state.phase.isScanning || state.phase.isIdle {
                state.apply(.failure(code: "helper_exited", message: "sleepycore closed its output before finishing"))
            }
            finishSession(client)
        }
    }

    private func apply(_ event: CoreEvent, from client: CoreClient) {
        state.apply(event)
        if event.ev == CoreEvent.doneEventName || event.ev == CoreEvent.errorEventName {
            // Closing stdin makes the helper exit on its own after the scan,
            // so no Go runtime stays in memory while results are on screen.
            client.closeInput()
        }
    }

    private func finishSession(_ client: CoreClient) {
        if self.client === client {
            self.client = nil
            activeScanID = nil
            scanTask = nil
        }
    }

    private func resetSession() {
        scanTask?.cancel()
        scanTask = nil
        client?.terminate()
        client = nil
        activeScanID = nil
    }
}
